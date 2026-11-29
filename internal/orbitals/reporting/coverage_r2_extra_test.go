package reporting

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/masterdata"
	posting "github.com/osmai4603-collab/accounting_engine/internal/orbitals/postingcompat"
	"github.com/shopspring/decimal"
)

type covR2CallCountRepo struct {
	*covFullRepo
	listAccountCalls    int
	failListAccountCall int
	listPostedCalls     int
	failListPostedCall  int
	dropAccountCall     int
	dropAccountID       uuid.UUID
}

func (r *covR2CallCountRepo) ListAccounts(ctx context.Context) ([]masterdata.Account, error) {
	r.listAccountCalls++
	if r.failListAccountCall == r.listAccountCalls {
		return nil, errors.New("R2_ACCOULTS_FAIL")
	}
	accounts, err := r.covFullRepo.ListAccounts(ctx)
	if err != nil || r.dropAccountCall != r.listAccountCalls {
		return accounts, err
	}
	result := make([]masterdata.Account, 0, len(accounts))
	for _, account := range accounts {
		if account.ID.UUID() != r.dropAccountID {
			result = append(result, account)
		}
	}
	return result, nil
}

func (r *covR2CallCountRepo) ListPostedEntries(ctx context.Context, start, end time.Time) ([]posting.JournalEntry, error) {
	r.listPostedCalls++
	if r.failListPostedCall == r.listPostedCalls {
		return nil, errors.New("R2_POSTED_FAIL")
	}
	return r.covFullRepo.ListPostedEntries(ctx, start, end)
}

type covR2RawPostedRepo struct{ *covFullRepo }

func (r *covR2RawPostedRepo) ListPostedEntries(context.Context, time.Time, time.Time) ([]posting.JournalEntry, error) {
	return append([]posting.JournalEntry(nil), r.entries...), nil
}

func TestCoverageR2EquityMovementsBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	companyID := fixture.companyID
	statutoryID, ociID := uuid.New(), uuid.New()
	accounts := append([]masterdata.Account(nil), fixture.repo.accounts...)
	accounts = append(accounts,
		covAccount(companyID, statutoryID, "3300", "Statutory reserve",
			masterdata.AccountTypeEquity, masterdata.SubClassStatutoryReserve),
		covAccount(companyID, ociID, "3400", "OCI reserve",
			masterdata.AccountTypeEquity, masterdata.SubClassOCIReserves),
	)

	closingOutbound := covEntry(t, companyID, fixture.start.AddDate(0, 0, 1),
		covLine(t, companyID, fixture.ids["retained"], "20", "0", "USD"),
		covLine(t, companyID, statutoryID, "0", "20", "USD"))
	closingOutbound.Classification = posting.EntryClassClosing
	closingInbound := covEntry(t, companyID, fixture.start.AddDate(0, 0, 2),
		covLine(t, companyID, ociID, "15", "0", "USD"),
		covLine(t, companyID, fixture.ids["retained"], "0", "15", "USD"))
	closingInbound.Classification = posting.EntryClassClosing
	ordinary := covEntry(t, companyID, fixture.start.AddDate(0, 0, 3),
		covLine(t, companyID, fixture.ids["retained"], "7", "0", "USD"),
		covLine(t, companyID, fixture.ids["dividends"], "3", "0", "USD"),
		covLine(t, companyID, fixture.ids["cash"], "0", "10", "USD"))
	reversal := covEntry(t, companyID, fixture.start.AddDate(0, 0, 4),
		covLine(t, companyID, fixture.ids["cash"], "9", "0", "USD"),
		covLine(t, companyID, fixture.ids["retained"], "0", "5", "USD"),
		covLine(t, companyID, fixture.ids["dividends"], "0", "4", "USD"))
	reversal.Classification = posting.EntryClassReversing
	draft := covEntry(t, companyID, fixture.start.AddDate(0, 0, 5),
		covLine(t, companyID, fixture.ids["retained"], "99", "0", "USD"),
		covLine(t, companyID, fixture.ids["cash"], "0", "99", "USD"))
	draft.Status = posting.EntryDraft

	base := &covBaseRepo{companyID: companyID, accounts: accounts, entries: []posting.JournalEntry{
		closingOutbound, closingInbound, ordinary, reversal, draft,
	}}
	repo := &covFullRepo{covBaseRepo: base}
	transfers, distributions, err := equityMovements(
		repo, accounts, fixture.start, fixture.end, "USD",
	)
	if err != nil {
		t.Fatalf("equity movements = %v", err)
	}
	for accountID, want := range map[uuid.UUID]string{
		fixture.ids["retained"]: "-5",
		statutoryID:             "20",
		ociID:                   "-15",
	} {
		if got := transfers[accountID].String(); got != want {
			t.Fatalf("transfer %s = %s; want %s", accountID, got, want)
		}
	}
	for accountID, want := range map[uuid.UUID]string{
		fixture.ids["retained"]:  "2",
		fixture.ids["dividends"]: "-1",
	} {
		if got := distributions[accountID].String(); got != want {
			t.Fatalf("distribution %s = %s; want %s", accountID, got, want)
		}
	}

	rawRepo := &covR2RawPostedRepo{covFullRepo: repo}
	if _, _, err := equityMovements(rawRepo, accounts, fixture.start, fixture.end, "USD"); err != nil {
		t.Fatalf("draft entry should be skipped: %v", err)
	}

	errRepo := &covFullRepo{
		covBaseRepo:   &covBaseRepo{companyID: companyID, accounts: accounts},
		listPostedErr: errors.New("posted entries offline"),
	}
	if _, _, err := equityMovements(errRepo, accounts, fixture.start, fixture.end, "USD"); !errors.Is(err, errRepo.listPostedErr) {
		t.Fatalf("posted entries error = %v", err)
	}

	unknownID := uuid.New()
	unknownEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 6),
		covLine(t, companyID, unknownID, "5", "0", "USD"),
		covLine(t, companyID, fixture.ids["cash"], "0", "5", "USD"))
	unknownBase := &covBaseRepo{companyID: companyID, accounts: accounts, entries: []posting.JournalEntry{unknownEntry}}
	if _, _, err := equityMovements(&covFullRepo{covBaseRepo: unknownBase}, accounts, fixture.start, fixture.end, "USD"); !errors.Is(err, ErrReportingAccountNotFound) {
		t.Fatalf("unknown account error = %v", err)
	}

	foreignEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 7),
		covLine(t, companyID, fixture.ids["retained"], "10", "0", "EUR"),
		covLine(t, companyID, fixture.ids["cash"], "0", "10", "EUR"))
	foreignBase := &covBaseRepo{companyID: companyID, accounts: accounts, entries: []posting.JournalEntry{foreignEntry}}
	if _, _, err := equityMovements(&covFullRepo{covBaseRepo: foreignBase}, accounts, fixture.start, fixture.end, "USD"); err == nil {
		t.Fatal("expected equity translation error")
	}
}

func TestCoverageR2GenerateIndirectBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	companyID := fixture.companyID
	investingID, financingID, nonCashID, invalidID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	accounts := append([]masterdata.Account(nil), fixture.repo.accounts...)
	investing := covAccount(companyID, investingID, "4200", "Investing income",
		masterdata.AccountTypeIncome, masterdata.SubClassOtherOperatingIncome)
	investing.IFRSCategory = ifrsCategoryInvesting
	financing := covAccount(companyID, financingID, "4300", "Financing income",
		masterdata.AccountTypeIncome, masterdata.SubClassFinanceIncome)
	financing.IFRSCategory = ifrsCategoryFinancing
	nonCash := covAccount(companyID, nonCashID, "4400", "Non-cash income",
		masterdata.AccountTypeIncome, masterdata.SubClassOtherOperatingIncome)
	nonCash.IsNonCashAdjustment = true
	invalid := covAccount(companyID, invalidID, "4500", "Unclassified income",
		masterdata.AccountTypeIncome, masterdata.SubClassOperatingRevenue)
	invalid.CashFlowActivity = "unknown"
	accounts = append(accounts, investing, financing, nonCash)

	for i := range accounts {
		if accounts[i].ID.UUID() == fixture.ids["capital"] {
			accounts[i].CashFlowActivity = cashFlowInvesting
		}
	}

	investingEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 11),
		covLine(t, companyID, fixture.ids["cash"], "30", "0", "USD"),
		covLine(t, companyID, investingID, "0", "30", "USD"))
	financingEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 12),
		covLine(t, companyID, fixture.ids["cash"], "25", "0", "USD"),
		covLine(t, companyID, financingID, "0", "25", "USD"))
	nonCashEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 13),
		covLine(t, companyID, fixture.ids["ppe"], "12", "0", "USD"),
		covLine(t, companyID, nonCashID, "0", "12", "USD"))
	capitalEntry := covEntry(t, companyID, fixture.start.AddDate(0, 0, 14),
		covLine(t, companyID, fixture.ids["cash"], "15", "0", "USD"),
		covLine(t, companyID, fixture.ids["capital"], "0", "15", "USD"))
	entries := append(append([]posting.JournalEntry(nil), fixture.repo.entries...),
		investingEntry, financingEntry, nonCashEntry, capitalEntry)
	repo := &covFullRepo{covBaseRepo: &covBaseRepo{companyID: companyID, accounts: accounts, entries: entries}}
	cashAccounts := map[uuid.UUID]masterdata.Account{
		fixture.ids["cash"]: accounts[0],
	}
	request := CashFlowRequest{
		StartDate: fixture.start, EndDate: fixture.end, Currency: "USD",
		Profile: CashFlowProfileIFRS18,
	}
	report := &CashFlow{}
	if err := NewCashFlowEngine(repo).generateIndirect(report, request, accounts, cashAccounts); err != nil {
		t.Fatalf("IFRS18 indirect cash flow = %v", err)
	}
	if report.OperatingCashFlow.IsZero() || report.InvestingCashFlow.IsZero() ||
		report.FinancingCashFlow.IsZero() || report.NonCashAdjustments.IsZero() {
		t.Fatalf("indirect totals = %+v", report)
	}
	foundOperatingProfit, foundNonCash := false, false
	for _, line := range report.OperatingActivities.Lines {
		if line.Code == "OPERATING_PROFIT" {
			foundOperatingProfit = true
		}
		if line.Code == "4400" {
			foundNonCash = true
		}
	}
	if !foundOperatingProfit || !foundNonCash {
		t.Fatalf("indirect lines = %+v", report.OperatingActivities.Lines)
	}

	for _, failCall := range []int{1, 2, 3, 4} {
		countRepo := &covR2CallCountRepo{covFullRepo: repo, failListAccountCall: failCall}
		if err := NewCashFlowEngine(countRepo).generateIndirect(&CashFlow{}, request, accounts, cashAccounts); err == nil {
			t.Fatalf("expected account error at call %d", failCall)
		}
	}
	for _, failCall := range []int{1, 2, 3, 4} {
		countRepo := &covR2CallCountRepo{covFullRepo: repo, failListPostedCall: failCall}
		if err := NewCashFlowEngine(countRepo).generateIndirect(&CashFlow{}, request, accounts, cashAccounts); err == nil {
			t.Fatalf("expected posted entries error at call %d", failCall)
		}
	}

	invalidAccounts := append(append([]masterdata.Account(nil), accounts...), invalid)
	invalidRepo := &covFullRepo{covBaseRepo: &covBaseRepo{companyID: companyID, accounts: invalidAccounts, entries: entries}}
	if err := NewCashFlowEngine(invalidRepo).generateIndirect(
		&CashFlow{}, request, invalidAccounts, cashAccounts,
	); !errors.Is(err, ErrCashFlowClassificationRequired) {
		t.Fatalf("invalid classification error = %v", err)
	}

	noCashAccounts := []masterdata.Account{nonCash, invalid}
	noCashRepo := &covFullRepo{covBaseRepo: &covBaseRepo{companyID: companyID, accounts: noCashAccounts}}
	if _, err := NewCashFlowEngine(noCashRepo).GenerateWithRequest(CashFlowRequest{
		StartDate: fixture.start, EndDate: fixture.end, Currency: "USD",
	}); !errors.Is(err, ErrCashFlowClassificationRequired) {
		t.Fatalf("no-cash classification fallback error = %v", err)
	}
}

func TestCoverageR2SmallReportingHelpers(t *testing.T) {
	fixture := covFixtureWithBase(t)
	ctx := context.Background()

	scoped, err := newCompanyReportingRepository(ctx, fixture.repo, fixture.companyID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if accounts, err := scoped.ListAccounts(ctx); err != nil || len(accounts) == 0 {
		t.Fatalf("as-of ListAccounts = %d, %v", len(accounts), err)
	}
	if periods, err := listFiscalPeriods(ctx, fixture.repo.covBaseRepo, masterdata.FiscalYear{}); err != nil || periods != nil {
		t.Fatalf("unsupported fiscal periods = %v, %v", periods, err)
	}

	liability := covAccount(fixture.companyID, uuid.New(), "2100", "Payable",
		masterdata.AccountTypeLiability, masterdata.SubClassTradePayables)
	if got := signedCashBalance(accountSide{debit: decimal.NewFromInt(1), credit: decimal.NewFromInt(3)}, liability); !got.Equal(decimal.NewFromInt(-2)) {
		t.Fatalf("signed cash balance = %s", got)
	}
}

func TestCoverageR2ReconcileErrorBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	totalCallsRepo := &covR2CallCountRepo{covFullRepo: fixture.repo}
	if _, err := NewStatementReconciler(totalCallsRepo).Reconcile(
		context.Background(), uuid.Nil, fixture.start, fixture.end, "USD",
	); err != nil {
		t.Fatalf("successful reconcile = %v", err)
	}
	maxCalls := totalCallsRepo.listAccountCalls
	for failCall := 1; failCall <= maxCalls; failCall++ {
		repo := &covR2CallCountRepo{
			covFullRepo:         fixture.repo,
			failListAccountCall: failCall,
		}
		_, err := NewStatementReconciler(repo).Reconcile(
			nil, uuid.Nil, fixture.start, fixture.end, " USD ",
		)
		if err == nil {
			t.Fatalf("expected reconcile error at account call %d", failCall)
		}
		if !strings.Contains(err.Error(), "reconciliation failed") && !strings.Contains(err.Error(), "R2_ACCOULTS_FAIL") {
			t.Fatalf("reconcile error at call %d = %v", failCall, err)
		}
	}

	dropRepo := &covR2CallCountRepo{
		covFullRepo:     fixture.repo,
		dropAccountCall: maxCalls,
		dropAccountID:   fixture.ids["ar"],
	}
	report, err := NewStatementReconciler(dropRepo).Reconcile(
		context.Background(), uuid.Nil, fixture.start, fixture.end, "USD",
	)
	if err != nil {
		t.Fatalf("reconcile with dropped account = %v", err)
	}
	if len(report.UnclassifiedAccounts) == 0 {
		t.Fatalf("expected unclassified accounts; report = %+v", report)
	}
}
