package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
	"github.com/shopspring/decimal"
)

func TestCoverageFinalClosingListAndScopeBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())

	// Multiple accounts, years and periods exercise the deterministic sorting.
	if err := d.CreateAccount(ctx, masterdata.Account{
		ID: types.NewAccountID(), CompanyID: f.companyID, Code: "0900", Name: "Secondary",
		Type: masterdata.AccountTypeAsset, NormalBalance: masterdata.NormalBalanceDebit, IsActive: true,
	}); err != nil {
		t.Fatalf("second account: %v", err)
	}
	earlierYear := types.NewFiscalYearID()
	if err := d.CreateFiscalYear(ctx, masterdata.FiscalYear{
		ID: earlierYear, CompanyID: f.companyID, Name: "FY25",
		StartDate: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), State: masterdata.FiscalYearOpen,
	}); err != nil {
		t.Fatalf("earlier fiscal year: %v", err)
	}
	if err := d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{
		ID: types.NewFiscalPeriodID(), CompanyID: f.companyID, FiscalYearID: f.yearID, Number: 2, Name: "Feb",
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
		State:     masterdata.PeriodOpen, Type: masterdata.FiscalPeriodTypeNormal,
	}); err != nil {
		t.Fatalf("second fiscal period: %v", err)
	}

	accounts, err := d.ListAccounts(ctx, f.companyID)
	if err != nil || len(accounts) != 2 || accounts[0].Code != "0900" {
		t.Fatalf("ListAccounts = %+v, %v", accounts, err)
	}
	years, err := d.ListFiscalYears(ctx, f.companyID)
	if err != nil || len(years) != 2 || years[0].ID != earlierYear {
		t.Fatalf("ListFiscalYears = %+v, %v", years, err)
	}
	periods, err := d.ListFiscalPeriods(ctx, f.companyID, f.yearID)
	if err != nil || len(periods) != 2 || periods[0].Number != 1 || periods[1].Number != 2 {
		t.Fatalf("ListFiscalPeriods = %+v, %v", periods, err)
	}

	if _, err := d.ListAccounts(otherCtx, f.companyID); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("ListAccounts scope mismatch = %v", err)
	}
	if _, err := d.ListFiscalYears(otherCtx, f.companyID); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("ListFiscalYears scope mismatch = %v", err)
	}
	if _, err := d.ListFiscalPeriods(otherCtx, f.companyID, f.yearID); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("ListFiscalPeriods scope mismatch = %v", err)
	}
	if _, err := d.ListEntriesByDateRange(otherCtx, f.companyID, time.Time{}, time.Time{}); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("ListEntriesByDateRange scope mismatch = %v", err)
	}
	if _, _, err := d.GetYearEndCloseRecord(otherCtx, f.companyID, f.yearID); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("GetYearEndCloseRecord scope mismatch = %v", err)
	}

	// Build posted entries around the requested window plus a draft and an
	// entry owned by another ledger, both of which must be filtered out.
	start := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		effectiveDate time.Time
		ledgerCtx     context.Context
	}{
		{name: "in-range-late", effectiveDate: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)},
		{name: "in-range-early", effectiveDate: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)},
		{name: "before-window", effectiveDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{name: "after-window", effectiveDate: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)},
		{name: "other-ledger", effectiveDate: time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC), ledgerCtx: storage.WithLedgerContext(ctx, "CF-OTHER")},
	} {
		postCtx := ctx
		if tc.ledgerCtx != nil {
			postCtx = tc.ledgerCtx
		}
		entry := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
		entry.EffectiveDate = tc.effectiveDate
		if err := d.SaveDraft(postCtx, entry); err != nil {
			t.Fatalf("%s save draft: %v", tc.name, err)
		}
		if _, err := d.CommitPosting(postCtx, storage.PostingCommit{Entry: entry, Operation: storage.OperationPost, ActorID: "cf"}); err != nil {
			t.Fatalf("%s post: %v", tc.name, err)
		}
	}
	draft := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	draft.EffectiveDate = time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC)
	if err := d.SaveDraft(ctx, draft); err != nil {
		t.Fatalf("in-window draft: %v", err)
	}

	entries, err := d.ListEntriesByDateRange(ctx, f.companyID, start, end)
	if err != nil {
		t.Fatalf("ListEntriesByDateRange: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ListEntriesByDateRange returned %d entries: %+v", len(entries), entries)
	}
	if entries[0].EffectiveDate.After(entries[1].EffectiveDate) {
		t.Fatalf("entries not sorted by effective date: %+v", entries)
	}
	// A zero start and end disable both cut-offs.
	all, err := d.ListEntriesByDateRange(ctx, f.companyID, time.Time{}, time.Time{})
	if err != nil || len(all) != 4 {
		t.Fatalf("unbounded ListEntriesByDateRange = %d, %v", len(all), err)
	}
}

func TestCoverageFinalClosingMutationAndRecordErrors(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.UpdateFiscalPeriodState(ctx, f.companyID, f.periodID, masterdata.PeriodSoftClosed, "a", "r"); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only UpdateFiscalPeriodState = %v", err)
	}
	if err := ro.UpdateFiscalYearState(ctx, f.companyID, f.yearID, masterdata.FiscalYearSoftClosed, "a", "r"); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only UpdateFiscalYearState = %v", err)
	}
	if err := ro.SaveYearEndCloseRecord(ctx, storage.YearEndCloseRecord{CompanyID: f.companyID, FiscalYearID: f.yearID}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only SaveYearEndCloseRecord = %v", err)
	}

	if err := d.UpdateFiscalPeriodState(ctx, types.NewCompanyID(), f.periodID, masterdata.PeriodSoftClosed, "a", "r"); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("UpdateFiscalPeriodState missing map = %v", err)
	}
	if err := d.UpdateFiscalPeriodState(ctx, f.companyID, types.NewFiscalPeriodID(), masterdata.PeriodSoftClosed, "a", "r"); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("UpdateFiscalPeriodState missing period = %v", err)
	}
	if err := d.UpdateFiscalYearState(ctx, types.NewCompanyID(), f.yearID, masterdata.FiscalYearSoftClosed, "a", "r"); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("UpdateFiscalYearState missing map = %v", err)
	}
	if err := d.UpdateFiscalYearState(ctx, f.companyID, types.NewFiscalYearID(), masterdata.FiscalYearSoftClosed, "a", "r"); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("UpdateFiscalYearState missing year = %v", err)
	}

	// No closings at all, then a closing for a different company/year.
	if _, found, err := d.GetYearEndCloseRecord(ctx, f.companyID, f.yearID); err != nil || found {
		t.Fatalf("GetYearEndCloseRecord nil map = %v, %v", found, err)
	}
	otherCompanyID := types.NewCompanyID()
	if err := d.SaveYearEndCloseRecord(ctx, storage.YearEndCloseRecord{CompanyID: otherCompanyID, FiscalYearID: f.yearID}); err != nil {
		t.Fatalf("SaveYearEndCloseRecord other company: %v", err)
	}
	if _, found, err := d.GetYearEndCloseRecord(ctx, f.companyID, f.yearID); err != nil || found {
		t.Fatalf("GetYearEndCloseRecord missing company map = %v, %v", found, err)
	}
	if err := d.SaveYearEndCloseRecord(ctx, storage.YearEndCloseRecord{
		CompanyID: f.companyID, FiscalYearID: f.yearID, ClosedBy: "a", ClosedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("SaveYearEndCloseRecord: %v", err)
	}
	if _, found, err := d.GetYearEndCloseRecord(ctx, f.companyID, types.NewFiscalYearID()); err != nil || found {
		t.Fatalf("GetYearEndCloseRecord missing record = %v, %v", found, err)
	}
	// Verify cloneYearEndCloseRecord deep-copies both slices and pointers.
	reopened := time.Now().UTC()
	originalEntryID := types.NewJournalEntryID()
	rec := storage.YearEndCloseRecord{
		CompanyID: f.companyID, FiscalYearID: f.yearID,
		ClosingEntryIDs: []types.JournalEntryID{originalEntryID}, ReopenedAt: &reopened,
	}
	if err := d.SaveYearEndCloseRecord(ctx, rec); err != nil {
		t.Fatalf("SaveYearEndCloseRecord with details: %v", err)
	}
	rec.ClosingEntryIDs[0] = types.NewJournalEntryID()
	stored, found, err := d.GetYearEndCloseRecord(ctx, f.companyID, f.yearID)
	if err != nil || !found || stored.ClosingEntryIDs[0] != originalEntryID || stored.ReopenedAt == nil {
		t.Fatalf("closing record was not defensively copied: %+v, %v, %v", stored, found, err)
	}
}

func TestCoverageFinalPolicyVersionBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	policyID := uuid.New()
	base := storage.PolicyVersion{
		CompanyID: f.companyID, PolicyID: policyID, Kind: storage.PolicyKindPosting, Version: 1,
		EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EffectiveTo:   timePtr(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)),
		Payload:       []byte(`{"max_backdating_days":1}`),
	}

	if err := d.AppendVersion(ctx, storage.PolicyVersion{}); err == nil {
		t.Fatal("AppendVersion should reject an invalid version")
	}
	invalidKind := base
	invalidKind.Kind = "bogus"
	if err := d.AppendVersion(ctx, invalidKind); err == nil {
		t.Fatal("AppendVersion should reject an unsupported kind")
	}
	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.AppendVersion(ctx, base); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only AppendVersion = %v", err)
	}
	if err := d.AppendVersion(ctx, base); err != nil {
		t.Fatalf("AppendVersion first: %v", err)
	}
	if err := d.AppendVersion(ctx, base); !errors.Is(err, storage.ErrPolicyVersionConflict) {
		t.Fatalf("AppendVersion duplicate key = %v", err)
	}
	overlapping := base
	overlapping.PolicyID = uuid.New()
	overlapping.Version = 2
	overlapping.EffectiveFrom = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if err := d.AppendVersion(ctx, overlapping); !errors.Is(err, storage.ErrPolicyVersionConflict) {
		t.Fatalf("AppendVersion overlapping window = %v", err)
	}
	// A different tenant's overlapping window is skipped by the overlap loop.
	otherTenant := base
	otherTenant.CompanyID = types.NewCompanyID()
	otherTenant.PolicyID = uuid.New()
	if err := d.AppendVersion(ctx, otherTenant); err != nil {
		t.Fatalf("AppendVersion other tenant: %v", err)
	}
	adjacent := base
	adjacent.PolicyID = uuid.New()
	adjacent.Version = 2
	adjacent.EffectiveFrom = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	adjacent.EffectiveTo = timePtr(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	if err := d.AppendVersion(ctx, adjacent); err != nil {
		t.Fatalf("AppendVersion adjacent window: %v", err)
	}

	if _, err := d.ListVersions(ctx, types.CompanyID{}, storage.PolicyKindPosting); !errors.Is(err, storage.ErrPolicyVersionNotFound) {
		t.Fatalf("ListVersions zero company = %v", err)
	}
	if _, err := d.ListVersions(ctx, f.companyID, "bogus"); !errors.Is(err, storage.ErrPolicyVersionNotFound) {
		t.Fatalf("ListVersions invalid kind = %v", err)
	}

	// Seed equal effective dates directly: the append-only overlap rules make
	// such a pair impossible through AppendVersion but ListVersions must still
	// break ties by version number.
	sameDayA := phase11PolicyVersionKey{companyID: f.companyID, policyID: uuid.New(), kind: storage.PolicyKindCurrency, version: 2}
	sameDayB := phase11PolicyVersionKey{companyID: f.companyID, policyID: uuid.New(), kind: storage.PolicyKindCurrency, version: 1}
	later := phase11PolicyVersionKey{companyID: f.companyID, policyID: uuid.New(), kind: storage.PolicyKindCurrency, version: 3}
	currencyBase := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := timePtr(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	d.policyVersions[sameDayA] = storage.PolicyVersion{CompanyID: f.companyID, Kind: storage.PolicyKindCurrency, Version: 2, EffectiveFrom: currencyBase, EffectiveTo: to, Payload: []byte(`{}`)}
	d.policyVersions[sameDayB] = storage.PolicyVersion{CompanyID: f.companyID, Kind: storage.PolicyKindCurrency, Version: 1, EffectiveFrom: currencyBase, EffectiveTo: to, Payload: []byte(`{}`)}
	d.policyVersions[later] = storage.PolicyVersion{CompanyID: f.companyID, Kind: storage.PolicyKindCurrency, Version: 3, EffectiveFrom: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), EffectiveTo: to, Payload: []byte(`{}`)}
	d.policyVersions[phase11PolicyVersionKey{companyID: types.NewCompanyID(), policyID: uuid.New(), kind: storage.PolicyKindCurrency, version: 9}] = storage.PolicyVersion{
		CompanyID: types.NewCompanyID(), Kind: storage.PolicyKindCurrency, Version: 9, EffectiveFrom: currencyBase, Payload: []byte(`{}`),
	}
	versions, err := d.ListVersions(ctx, f.companyID, storage.PolicyKindCurrency)
	if err != nil || len(versions) != 3 {
		t.Fatalf("ListVersions = %d versions, %v", len(versions), err)
	}
	if versions[0].Version != 1 || versions[1].Version != 2 || versions[2].Version != 3 {
		t.Fatalf("ListVersions ordering = %d, %d, %d", versions[0].Version, versions[1].Version, versions[2].Version)
	}
	// clonePolicyVersion deep-copies payload and effective bounds.
	versions[0].Payload[0] = 'X'
	*versions[0].EffectiveTo = versions[0].EffectiveTo.Add(time.Hour)
	if got := d.policyVersions[sameDayB]; string(got.Payload) != "{}" || !got.EffectiveTo.Equal(*to) {
		t.Fatalf("ListVersions returned aliased policy state: %+v", got)
	}
}

func TestCoverageFinalEntryLedgerAndBalanceErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	if _, err := d.GetTransactionBalances(ctx, ledgerFilter(types.CompanyID{}, f.accountID)); err == nil {
		t.Fatal("GetTransactionBalances should require a company")
	}
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())
	if _, err := d.GetTransactionBalances(otherCtx, ledgerFilter(f.companyID, f.accountID)); !errors.Is(err, storage.ErrScopeViolation) {
		t.Fatalf("GetTransactionBalances scope mismatch = %v", err)
	}

	// A posted fact with a line missing its id makes the projection fail.
	invalid := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	invalid.Status = journal.EntryPosted
	invalid.Lines[0].ID = types.JournalEntryLineID{}
	d.entries[f.companyID] = map[types.JournalEntryID]journal.JournalEntry{invalid.ID: invalid}
	if _, err := d.GetTransactionBalances(ctx, ledgerFilter(f.companyID, f.accountID)); err == nil {
		t.Fatal("GetTransactionBalances should propagate projection errors")
	}
	delete(d.entries[f.companyID], invalid.ID)

	companyCtx := context.Background()
	unknownCompany := types.NewCompanyID()
	if err := d.CreateCompany(companyCtx, masterdata.Company{
		ID: unknownCompany, Code: "CF-BAL", LegalName: "Balance Co",
		FunctionalCurrency: "EUR", PresentationCurrency: "EUR", Active: true,
	}); err != nil {
		t.Fatalf("balance company: %v", err)
	}
	// Empty currency falls back to the company's functional currency.
	if _, err := d.GetAccountBalance(ctx, unknownCompany, f.accountID, time.Time{}, ""); err != nil {
		t.Fatalf("GetAccountBalance default currency: %v", err)
	}

	entry := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	entry.PostingDate = time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: entry, Operation: storage.OperationPost}); err != nil {
		t.Fatalf("post balance entry: %v", err)
	}
	if got, err := d.GetAccountBalance(ctx, f.companyID, f.accountID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "USD"); err != nil || !got.IsZero() {
		t.Fatalf("GetAccountBalance before as-of = %s, %v", got, err)
	}
	// Lines without functional currencies exercise both fallback lookups.
	otherAccount := types.NewAccountID()
	fallbackEntry := p2MemoryEntry(f.companyID, f.journalID, otherAccount, types.NewJournalEntryID())
	usd, _ := types.NewMoney(decimal.NewFromInt(1), "USD")
	zeroMoney := types.Money{}
	fallbackEntry.Lines = []journal.EntryLine{
		{ID: types.NewJournalEntryLineID(), AccountID: otherAccount, TransactionCurrency: "", FunctionalDebit: zeroMoney, FunctionalCredit: usd},
		{ID: types.NewJournalEntryLineID(), AccountID: otherAccount, TransactionCurrency: "", FunctionalDebit: zeroMoney, FunctionalCredit: zeroMoney},
	}
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: fallbackEntry, Operation: storage.OperationPost}); err != nil {
		t.Fatalf("post fallback entry: %v", err)
	}
	if _, err := d.GetAccountBalance(ctx, f.companyID, otherAccount, time.Time{}, "USD"); err != nil {
		t.Fatalf("GetAccountBalance fallback currencies: %v", err)
	}
	if got, err := d.GetAccountBalance(ctx, f.companyID, otherAccount, time.Time{}, "EUR"); err != nil || !got.IsZero() {
		t.Fatalf("GetAccountBalance currency filter = %s, %v", got, err)
	}
}
