package reporting

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/masterdata"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	posting "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
)

var errR2Update = errors.New("r2 state update failed")

type covR2StateRepo struct {
	*covFullRepo
	periodCalls    []masterdata.PeriodState
	yearCalls      []masterdata.FiscalYearState
	failPeriodCall int
	failYearCall   int
}

func (r *covR2StateRepo) UpdatePeriodStateForCompanyContext(
	_ context.Context, _, _ uuid.UUID, state masterdata.PeriodState,
) error {
	r.periodCalls = append(r.periodCalls, state)
	if r.failPeriodCall == len(r.periodCalls) {
		return errR2Update
	}
	return nil
}

func (r *covR2StateRepo) UpdateFiscalYearStateForCompanyContext(
	_ context.Context, _, _ uuid.UUID, state masterdata.FiscalYearState,
) error {
	r.yearCalls = append(r.yearCalls, state)
	if r.failYearCall == len(r.yearCalls) {
		return errR2Update
	}
	return nil
}

type covR2HistoryRequiredRepo struct{ *covFullRepo }

func (r *covR2HistoryRequiredRepo) IsFirstFiscalYearForCompanyContext(
	context.Context, uuid.UUID, uuid.UUID,
) (bool, error) {
	return false, ErrFiscalYearHistoryRepositoryRequired
}

type covR2EntryLookupRepo struct{ *covFullRepo }

func (r *covR2EntryLookupRepo) GetEntryByIDForCompanyContext(
	_ context.Context, _, entryID uuid.UUID,
) (posting.JournalEntry, error) {
	for _, entry := range r.entries {
		if entry.ID == entryID {
			return entry, nil
		}
	}
	return posting.JournalEntry{}, errors.New("entry not found")
}

func covR2MatchingClosingEntry(
	t *testing.T, fixture covFixture, year masterdata.FiscalYear, periods []masterdata.FiscalPeriod,
) posting.JournalEntry {
	t.Helper()
	generated, netIncome, err := generateYearEndEntries(
		year, periods, uuid.New(), fixture.ids["retained"], "USD",
		ClosingOptions{Policy: ClosingPolicyDirectToRetainedEarnings}, fixture.repo.accounts, fixture.repo.entries,
	)
	if err != nil || len(generated) != 1 || netIncome.IsZero() {
		t.Fatalf("generated closing entries = %d, %s, %v", len(generated), netIncome, err)
	}
	entry := generated[0]
	entry.ID = uuid.New()
	entry.CompanyID = fixture.companyID
	entry.EntryDate = year.StartDate.AddDate(0, 0, 10)
	entry.Status = posting.EntryPosted
	for i := range entry.Lines {
		entry.Lines[i].CompanyID = fixture.companyID
	}
	return entry
}

func covR2ConfirmFixture(t *testing.T) (*covR2StateRepo, covFixture, masterdata.FiscalYear, posting.JournalEntry) {
	t.Helper()
	fixture, year, periods := covClosingYearFixture(t)
	stateRepo := &covR2StateRepo{covFullRepo: fixture.repo}
	entry := covR2MatchingClosingEntry(t, fixture, year, periods)
	stateRepo.entries = append(stateRepo.entries, entry)
	return stateRepo, fixture, year, entry
}

func TestCoverageR2ConfirmCloseReachableBranches(t *testing.T) {
	ctx := context.Background()

	if err := NewClosingEngine(&covR2StateRepo{covFullRepo: covFixtureWithBase(t).repo}).
		ConfirmFiscalYearCloseContext(ctx, masterdata.FiscalYear{}, uuid.New()); !errors.Is(err, errFiscalYearNotFound) {
		t.Fatalf("nil year ID error = %v", err)
	}

	fixture := covFixtureWithBase(t)
	if err := NewClosingEngine(&covR2StateRepo{covFullRepo: fixture.repo}).ConfirmFiscalYearCloseContext(
		ctx, masterdata.FiscalYear{ID: financialtypes.FiscalYearID(uuid.New())}, uuid.New(),
	); !errors.Is(err, ErrCompanyScopeRequired) {
		t.Fatalf("nil company error = %v", err)
	}

	repo, _, year, entry := covR2ConfirmFixture(t)
	repo.yearErr = errors.New("year offline")
	if err := NewClosingEngine(repo).ConfirmFiscalYearCloseContext(ctx, year, entry.ID); !errors.Is(err, repo.yearErr) {
		t.Fatalf("year error = %v", err)
	}
	repo.yearErr = nil

	wrongCompanyYear := year
	wrongCompanyYear.CompanyID = financialtypes.CompanyID(uuid.New())
	repo.years[year.ID.UUID()] = wrongCompanyYear
	if err := NewClosingEngine(repo).ConfirmFiscalYearCloseContext(ctx, year, entry.ID); !errors.Is(err, errFiscalYearNotFound) {
		t.Fatalf("wrong stored company error = %v", err)
	}
	repo.years[year.ID.UUID()] = year

	repo.periodsErr = errors.New("periods offline")
	if err := NewClosingEngine(repo).ConfirmFiscalYearCloseContext(ctx, year, entry.ID); !errors.Is(err, repo.periodsErr) {
		t.Fatalf("periods error = %v", err)
	}
	repo.periodsErr = nil

	repo.entryErr = errors.New("entry offline")
	if err := NewClosingEngine(repo).ConfirmFiscalYearCloseContext(ctx, year, entry.ID); !errors.Is(err, repo.entryErr) {
		t.Fatalf("entry error = %v", err)
	}
	repo.entryErr = nil

	mutate := func(t *testing.T, change func(*posting.JournalEntry), want string) {
		t.Helper()
		mutatedRepo, _, mutatedYear, mutatedEntry := covR2ConfirmFixture(t)
		change(&mutatedEntry)
		mutatedRepo.entries[len(mutatedRepo.entries)-1] = mutatedEntry
		err := NewClosingEngine(mutatedRepo).ConfirmFiscalYearCloseContext(ctx, mutatedYear, mutatedEntry.ID)
		if !errors.Is(err, ErrClosingMoveNotPosted) || !strings.Contains(err.Error(), want) {
			t.Fatalf("mutated closing error = %v; want %q", err, want)
		}
	}

	mutate(t, func(entry *posting.JournalEntry) { entry.Status = posting.EntryDraft }, "invalid status")
	mutate(t, func(entry *posting.JournalEntry) {
		entry.Classification = posting.EntryClassOpening
	}, "invalid status")
	mutate(t, func(entry *posting.JournalEntry) { entry.DocumentReference = "UNKNOWN" }, "invalid status")
	mutate(t, func(entry *posting.JournalEntry) { entry.TargetPeriodNumber = 12 }, "invalid status")
	mutate(t, func(entry *posting.JournalEntry) { entry.AdjustmentAuthorized = false }, "invalid status")
	mutate(t, func(entry *posting.JournalEntry) {
		entry.EntryDate = time.Time{}
		entry.Date = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	}, "outside fiscal year")
	mutate(t, func(entry *posting.JournalEntry) { entry.PeriodID = uuid.New() }, "not assigned to period 13")
	mutate(t, func(entry *posting.JournalEntry) {
		entry.TransactionCurrency = ""
		for i := range entry.Lines {
			entry.Lines[i].Debit = financialtypes.Money{}
			entry.Lines[i].Credit = financialtypes.Money{}
			entry.Lines[i].FunctionalDebit = financialtypes.Money{}
			entry.Lines[i].FunctionalCredit = financialtypes.Money{}
			entry.Lines[i].TransactionCurrency = ""
		}
	}, "no currency")
	mutate(t, func(entry *posting.JournalEntry) {
		line := entry.Lines[0]
		line.FunctionalDebit = covMoney(t, "1", "EUR")
		line.Debit = covMoney(t, "1", "EUR")
		line.TransactionCurrency = "EUR"
		entry.Lines[0] = line
	}, "differs from")

	periodRepo, _, periodYear, periodEntry := covR2ConfirmFixture(t)
	for _, period := range periodRepo.periods[periodYear.ID.UUID()] {
		if period.Number >= 1 && period.Number <= 12 {
			period.State = masterdata.PeriodOpen
			periodRepo.periods[periodYear.ID.UUID()][period.Number-1] = period
			break
		}
	}
	if err := NewClosingEngine(periodRepo).ConfirmFiscalYearCloseContext(ctx, periodYear, periodEntry.ID); err == nil {
		t.Fatal("expected monthly period error")
	}

	missingRepo, _, missingYear, missingEntry := covR2ConfirmFixture(t)
	periods := append([]masterdata.FiscalPeriod(nil), missingRepo.periods[missingYear.ID.UUID()]...)
	missingRepo.periods[missingYear.ID.UUID()] = deleteR2Period(periods, 13)
	if err := NewClosingEngine(missingRepo).ConfirmFiscalYearCloseContext(ctx, missingYear, missingEntry.ID); !errors.Is(err, ErrPeriodsNotHardClosed) {
		t.Fatalf("missing period 13 error = %v", err)
	}

	accountsRepo, _, accountsYear, accountsEntry := covR2ConfirmFixture(t)
	accountsRepo.listAccountsErr = errors.New("accounts offline")
	if err := NewClosingEngine(accountsRepo).ConfirmFiscalYearCloseContext(ctx, accountsYear, accountsEntry.ID); !errors.Is(err, accountsRepo.listAccountsErr) {
		t.Fatalf("content accounts error = %v", err)
	}
	accountsRepo.listAccountsErr = nil

	entriesRepo, _, entriesYear, entriesEntry := covR2ConfirmFixture(t)
	entriesRepo.listEntriesErr = errors.New("company entries offline")
	if err := NewClosingEngine(entriesRepo).ConfirmFiscalYearCloseContext(ctx, entriesYear, entriesEntry.ID); !errors.Is(err, entriesRepo.listEntriesErr) {
		t.Fatalf("content entries error = %v", err)
	}
}

func TestCoverageR2ConfirmCloseWrongEntryCompany(t *testing.T) {
	ctx := context.Background()
	repo, _, year, entry := covR2ConfirmFixture(t)
	entry.CompanyID = uuid.New()
	repo.entries[len(repo.entries)-1] = entry
	lookupRepo := &covR2EntryLookupRepo{covFullRepo: repo.covFullRepo}
	err := NewClosingEngine(lookupRepo).ConfirmFiscalYearCloseContext(ctx, year, entry.ID)
	if !errors.Is(err, ErrClosingMoveNotPosted) || !strings.Contains(err.Error(), "invalid status") {
		t.Fatalf("wrong entry company error = %v", err)
	}
}

func deleteR2Period(periods []masterdata.FiscalPeriod, number int) []masterdata.FiscalPeriod {
	result := make([]masterdata.FiscalPeriod, 0, len(periods))
	for _, period := range periods {
		if int(period.Number) != number {
			result = append(result, period)
		}
	}
	return result
}

func TestCoverageR2ConfirmCloseContentAndStateTransitions(t *testing.T) {
	ctx := context.Background()

	// Generated closing lines are normalized before comparison, so a posted
	// entry generated from the same policy can be confirmed.
	successRepo, _, successYear, successEntry := covR2ConfirmFixture(t)
	if err := NewClosingEngine(successRepo).ConfirmFiscalYearCloseContext(ctx, successYear, successEntry.ID); err != nil {
		t.Fatalf("generated closing confirmation = %v", err)
	}
	if len(successRepo.periodCalls) != 4 || len(successRepo.yearCalls) != 2 {
		t.Fatalf("success state updates = %v, %v", successRepo.periodCalls, successRepo.yearCalls)
	}

	// A failure while closing period 13 must not attempt a rollback.
	firstPeriodRepo, _, firstPeriodYear, firstPeriodEntry := covR2ConfirmFixture(t)
	firstPeriodRepo.failPeriodCall = 1
	if err := NewClosingEngine(firstPeriodRepo).ConfirmFiscalYearCloseContext(ctx, firstPeriodYear, firstPeriodEntry.ID); !errors.Is(err, errR2Update) {
		t.Fatalf("first period update error = %v", err)
	}
	if len(firstPeriodRepo.periodCalls) != 1 || len(firstPeriodRepo.yearCalls) != 0 {
		t.Fatalf("first period state updates = %v, %v", firstPeriodRepo.periodCalls, firstPeriodRepo.yearCalls)
	}

	// A failure after the first period transition rolls back that transition.
	rollbackRepo, _, rollbackYear, rollbackEntry := covR2ConfirmFixture(t)
	rollbackRepo.failPeriodCall = 2
	if err := NewClosingEngine(rollbackRepo).ConfirmFiscalYearCloseContext(ctx, rollbackYear, rollbackEntry.ID); !errors.Is(err, errR2Update) {
		t.Fatalf("period rollback error = %v", err)
	}
	if len(rollbackRepo.periodCalls) != 3 || len(rollbackRepo.yearCalls) != 0 {
		t.Fatalf("period rollback state updates = %v, %v", rollbackRepo.periodCalls, rollbackRepo.yearCalls)
	}

	// A failure while transitioning the fiscal year rolls back closed periods.
	yearRepo, _, yearYear, yearEntry := covR2ConfirmFixture(t)
	yearRepo.failYearCall = 1
	if err := NewClosingEngine(yearRepo).ConfirmFiscalYearCloseContext(ctx, yearYear, yearEntry.ID); !errors.Is(err, errR2Update) {
		t.Fatalf("year update error = %v", err)
	}
	if len(yearRepo.periodCalls) != 6 || len(yearRepo.yearCalls) != 1 {
		t.Fatalf("year rollback state updates = %v, %v", yearRepo.periodCalls, yearRepo.yearCalls)
	}

	hardClosedRepo, _, hardClosedYear, hardClosedEntry := covR2ConfirmFixture(t)
	hardClosedYear.State = masterdata.FiscalYearHardClosed
	hardClosedRepo.years[hardClosedYear.ID.UUID()] = hardClosedYear
	if err := NewClosingEngine(hardClosedRepo).ConfirmFiscalYearCloseContext(ctx, hardClosedYear, hardClosedEntry.ID); err != nil {
		t.Fatalf("hard-closed year confirmation = %v", err)
	}
	if len(hardClosedRepo.yearCalls) != 0 {
		t.Fatalf("hard-closed year updates = %v", hardClosedRepo.yearCalls)
	}

	softClosedRepo, _, softClosedYear, softClosedEntry := covR2ConfirmFixture(t)
	softClosedYear.State = masterdata.FiscalYearSoftClosed
	softClosedRepo.years[softClosedYear.ID.UUID()] = softClosedYear
	if err := NewClosingEngine(softClosedRepo).ConfirmFiscalYearCloseContext(ctx, softClosedYear, softClosedEntry.ID); err != nil {
		t.Fatalf("soft-closed year confirmation = %v", err)
	}
	if len(softClosedRepo.yearCalls) != 1 || softClosedRepo.yearCalls[0] != masterdata.FiscalYearHardClosed {
		t.Fatalf("soft-closed year updates = %v", softClosedRepo.yearCalls)
	}

	invalidStateRepo, _, invalidStateYear, invalidStateEntry := covR2ConfirmFixture(t)
	invalidStateYear.State = masterdata.FiscalYearState("invalid")
	invalidStateRepo.years[invalidStateYear.ID.UUID()] = invalidStateYear
	if err := NewClosingEngine(invalidStateRepo).ConfirmFiscalYearCloseContext(ctx, invalidStateYear, invalidStateEntry.ID); !errors.Is(err, masterdata.ErrPeriodTransitionNeedsAudit) &&
		!errors.Is(err, ErrPeriodsNotHardClosed) {
		t.Fatalf("invalid year state error = %v", err)
	}

	outOfRangeRepo, _, outOfRangeYear, outOfRangeEntry := covR2ConfirmFixture(t)
	outOfRangeEntry.EntryDate = outOfRangeYear.StartDate.AddDate(0, 0, -1)
	outOfRangeEntry.Date = outOfRangeEntry.EntryDate
	outOfRangeRepo.entries[len(outOfRangeRepo.entries)-1] = outOfRangeEntry
	if err := NewClosingEngine(outOfRangeRepo).ConfirmFiscalYearCloseContext(ctx, outOfRangeYear, outOfRangeEntry.ID); !errors.Is(err, ErrClosingMoveNotPosted) ||
		!strings.Contains(err.Error(), "outside fiscal year") {
		t.Fatalf("out-of-range entry error = %v", err)
	}
}

func TestCoverageR2OpeningMoveBranches(t *testing.T) {
	ctx := context.Background()
	fixture, year, periods := covClosingYearFixture(t)
	journalID := uuid.New()

	engine := NewClosingEngine(fixture.repo)
	for _, invalid := range []struct {
		year     masterdata.FiscalYear
		journal  uuid.UUID
		currency string
	}{
		{masterdata.FiscalYear{}, journalID, "USD"},
		{masterdata.FiscalYear{StartDate: fixture.start}, uuid.Nil, "USD"},
		{masterdata.FiscalYear{StartDate: fixture.start, ID: financialtypes.FiscalYearID(uuid.New())}, journalID, ""},
	} {
		if _, err := engine.GenerateOpeningMoveContext(ctx, invalid.year, invalid.journal, invalid.currency); !errors.Is(err, ErrInvalidOpeningYear) {
			t.Fatalf("invalid opening year error = %v", err)
		}
	}

	fixture.repo.periodsErr = errors.New("periods offline")
	if _, err := engine.GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, fixture.repo.periodsErr) {
		t.Fatalf("periods error = %v", err)
	}
	fixture.repo.periodsErr = nil

	fixture.repo.firstYear = false
	if _, err := engine.GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, ErrOpeningMoveNotRequired) {
		t.Fatalf("non-first year error = %v", err)
	}
	fixture.repo.firstYear = true

	if _, err := engine.GenerateOpeningMoveContext(nil, year, journalID, "USD"); err == nil ||
		!strings.Contains(err.Error(), "reporting context is required") {
		t.Fatalf("nil context error = %v", err)
	}

	fixture.repo.listAccountsErr = errors.New("accounts offline")
	if _, err := engine.GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, fixture.repo.listAccountsErr) {
		t.Fatalf("accounts error = %v", err)
	}
	fixture.repo.listAccountsErr = nil

	fixture.repo.listEntriesErr = errors.New("entries offline")
	if _, err := engine.GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, fixture.repo.listEntriesErr) {
		t.Fatalf("opening balances entries error = %v", err)
	}
	fixture.repo.listEntriesErr = nil

	opening, err := engine.GenerateOpeningMoveContext(ctx, year, journalID, "USD")
	if err != nil || opening.ID == uuid.Nil || opening.Classification != posting.EntryClassOpening ||
		opening.TargetPeriodNumber != 1 || opening.PeriodID != periods[0].ID.UUID() {
		t.Fatalf("opening move = %+v, %v", opening, err)
	}

	historyRepo := &covR2HistoryRequiredRepo{covFullRepo: &covFullRepo{
		covBaseRepo: &covBaseRepo{companyID: fixture.companyID, accounts: fixture.repo.accounts},
		periods:     fixture.repo.periods,
	}}
	if _, err := NewClosingEngine(historyRepo).GenerateOpeningMoveContext(ctx, year, journalID, "USD"); err != nil {
		t.Fatalf("no-prior-activity fallback = %v", err)
	}
	priorEntry := covEntry(t, fixture.companyID, fixture.start.Add(-time.Hour),
		covLine(t, fixture.companyID, fixture.ids["cash"], "1", "0", "USD"),
		covLine(t, fixture.companyID, fixture.ids["capital"], "0", "1", "USD"))
	historyRepo.entries = []posting.JournalEntry{priorEntry}
	if _, err := NewClosingEngine(historyRepo).GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, ErrOpeningMoveNotRequired) {
		t.Fatalf("fallback prior activity error = %v", err)
	}
	historyRepo.listEntriesErr = errors.New("company entries offline")
	if _, err := NewClosingEngine(historyRepo).GenerateOpeningMoveContext(ctx, year, journalID, "USD"); !errors.Is(err, historyRepo.listEntriesErr) {
		t.Fatalf("fallback company entries error = %v", err)
	}

	priorRepo := &covFullRepo{covBaseRepo: &covBaseRepo{companyID: fixture.companyID}}
	priorRepo.listPostedErr = errors.New("posted entries offline")
	if err := rejectOpeningMoveAfterPriorActivity(priorRepo, fixture.start); !errors.Is(err, priorRepo.listPostedErr) {
		t.Fatalf("reject helper error = %v", err)
	}
	priorRepo.listPostedErr = nil
	if err := rejectOpeningMoveAfterPriorActivity(priorRepo, fixture.start); err != nil {
		t.Fatalf("empty prior activity = %v", err)
	}
	priorRepo.entries = []posting.JournalEntry{priorEntry}
	if err := rejectOpeningMoveAfterPriorActivity(priorRepo, fixture.start); !errors.Is(err, ErrOpeningMoveNotRequired) {
		t.Fatalf("reject helper prior activity = %v", err)
	}

	incomeFixture, incomeYear, _ := covClosingYearFixture(t)
	incomeFixture.repo.entries = append(incomeFixture.repo.entries,
		covEntry(t, incomeFixture.companyID, incomeYear.StartDate.Add(-48*time.Hour),
			covLine(t, incomeFixture.companyID, incomeFixture.ids["cash"], "30", "0", "USD"),
			covLine(t, incomeFixture.companyID, incomeFixture.ids["revenue"], "0", "30", "USD")),
		covEntry(t, incomeFixture.companyID, incomeYear.StartDate.Add(-24*time.Hour),
			covLine(t, incomeFixture.companyID, incomeFixture.ids["cogs"], "7", "0", "USD"),
			covLine(t, incomeFixture.companyID, incomeFixture.ids["cash"], "0", "7", "USD")),
	)
	incomeOpening, err := NewClosingEngine(incomeFixture.repo).GenerateOpeningMoveContext(ctx, incomeYear, uuid.New(), "USD")
	if err != nil || incomeOpening.ID == uuid.Nil {
		t.Fatalf("income opening move = %+v, %v", incomeOpening, err)
	}
}
