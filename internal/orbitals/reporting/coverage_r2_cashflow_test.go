package reporting

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/masterdata"
	posting "github.com/osmai4603-collab/accounting_engine/internal/orbitals/postingcompat"
	"github.com/shopspring/decimal"
)

type covR2DatedBalanceRepo struct {
	*covFullRepo
	opening map[uuid.UUID]posting.AccountPeriodBalance
	closing map[uuid.UUID]posting.AccountPeriodBalance
	cutoff  time.Time
}

func (r *covR2DatedBalanceRepo) ReadAccountPeriodBalancesContext(
	_ context.Context, _, end time.Time, _ string, _ bool,
) (map[uuid.UUID]posting.AccountPeriodBalance, bool, error) {
	if end.Before(r.cutoff) {
		return r.opening, true, nil
	}
	return r.closing, true, nil
}

func covR2CashLines(t *testing.T, fixture covFixture) []posting.JournalEntryLine {
	t.Helper()
	lines := make([]posting.JournalEntryLine, 0)
	for _, entry := range fixture.repo.entries {
		for _, line := range entry.Lines {
			if line.AccountID == fixture.ids["cash"] {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func covR2EurCashEntry(t *testing.T, fixture covFixture, date time.Time) posting.JournalEntry {
	t.Helper()
	entry := covEntry(t, fixture.companyID, date,
		covLine(t, fixture.companyID, fixture.ids["cash"], "1", "0", "USD"),
		covLine(t, fixture.companyID, fixture.ids["capital"], "0", "1", "USD"))
	debit := covMoney(t, "25", "EUR")
	zero := covMoney(t, "0", "EUR")
	entry.TransactionCurrency = "EUR"
	entry.Lines[0].Debit, entry.Lines[0].Credit = debit, zero
	entry.Lines[0].FunctionalDebit, entry.Lines[0].FunctionalCredit = debit, zero
	entry.Lines[0].TransactionAmount, entry.Lines[0].TransactionCurrency = debit, "EUR"
	entry.Lines[1].Debit, entry.Lines[1].Credit = zero, zero
	entry.Lines[1].FunctionalDebit, entry.Lines[1].FunctionalCredit = zero, debit
	entry.Lines[1].TransactionAmount, entry.Lines[1].TransactionCurrency = debit, "EUR"
	return entry
}

func TestCoverageR2CashFlowRequestBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	engine := NewCashFlowEngine(fixture.repo)

	invalidRequests := []CashFlowRequest{
		{StartDate: fixture.end, EndDate: fixture.start, Currency: "USD"},
		{StartDate: fixture.start, EndDate: fixture.end, Currency: "USD", Method: "unknown"},
		{StartDate: fixture.start, EndDate: fixture.end, Currency: "USD", Profile: "unknown"},
		{
			StartDate: fixture.start, EndDate: fixture.end, Currency: "USD",
			NonCashTransactions: []NonCashTransaction{{Code: " ", Description: "desc", Amount: decimal.NewFromInt(1), Currency: "USD"}},
		},
	}
	for _, request := range invalidRequests {
		if _, err := engine.GenerateWithRequest(request); !errors.Is(err, ErrInvalidCashFlowRequest) {
			t.Fatalf("invalid request %+v error = %v", request, err)
		}
	}

	fixture.repo.listAccountsErr = errors.New("accounts offline")
	if _, err := engine.GenerateWithRequest(CashFlowRequest{
		StartDate: fixture.start, EndDate: fixture.end, Currency: "USD",
	}); !errors.Is(err, fixture.repo.listAccountsErr) {
		t.Fatalf("accounts error = %v", err)
	}
	fixture.repo.listAccountsErr = nil

	policyRequest := CashFlowRequest{
		StartDate: fixture.start, EndDate: fixture.end, Currency: "USD",
		Policy: CashFlowPolicy{CashEquivalentAccountIDs: []uuid.UUID{uuid.New()}},
	}
	if _, err := engine.GenerateWithRequest(policyRequest); !errors.Is(err, ErrInvalidCashFlowRequest) {
		t.Fatalf("cash policy error = %v", err)
	}

	invalidAccount := covAccount(fixture.companyID, uuid.New(), "9100", "Unclassified",
		masterdata.AccountTypeIncome, masterdata.SubClassOperatingRevenue)
	invalidAccount.CashFlowActivity = "unknown"
	policyFixture := covFixtureWithBase(t)
	policyFixture.repo.accounts = []masterdata.Account{invalidAccount}
	if _, err := NewCashFlowEngine(policyFixture.repo).GenerateWithRequest(CashFlowRequest{
		StartDate: policyFixture.start, EndDate: policyFixture.end, Currency: "USD",
	}); !errors.Is(err, ErrCashFlowClassificationRequired) {
		t.Fatalf("cash policy fallback classification error = %v", err)
	}

	balancesFixture := covFixtureWithBase(t)
	balancesFixture.repo.listPostedErr = errors.New("ledger offline")
	if _, err := NewCashFlowEngine(balancesFixture.repo).GenerateWithRequest(CashFlowRequest{
		StartDate: balancesFixture.start, EndDate: balancesFixture.end, Currency: "USD",
	}); !errors.Is(err, balancesFixture.repo.listPostedErr) {
		t.Fatalf("cash balances error = %v", err)
	}

	translationFixture := covFixtureWithBase(t)
	translationFixture.repo.entries = append(translationFixture.repo.entries,
		covR2EurCashEntry(t, translationFixture, translationFixture.start.Add(5*24*time.Hour)))
	translated, err := NewCashFlowEngine(&covR2RateRepo{covFullRepo: translationFixture.repo}).
		GenerateWithRequest(CashFlowRequest{
			StartDate: translationFixture.start, EndDate: translationFixture.end, Currency: "USD",
		})
	if err != nil {
		t.Fatalf("translated cash flow = %v", err)
	}
	if translated.Currency != "USD" {
		t.Fatalf("translated currency = %q", translated.Currency)
	}

	unbalancedFixture := covFixtureWithBase(t)
	openingBalances := map[uuid.UUID]posting.AccountPeriodBalance{
		unbalancedFixture.ids["cash"]: {AccountID: unbalancedFixture.ids["cash"], EndingDebit: decimal.NewFromInt(500)},
		unbalancedFixture.ids["ap"]:   {AccountID: unbalancedFixture.ids["ap"], EndingCredit: decimal.NewFromInt(100)},
	}
	closingBalances := map[uuid.UUID]posting.AccountPeriodBalance{
		unbalancedFixture.ids["cash"]: {AccountID: unbalancedFixture.ids["cash"], EndingDebit: decimal.NewFromInt(500)},
		unbalancedFixture.ids["ap"]:   {AccountID: unbalancedFixture.ids["ap"], EndingCredit: decimal.NewFromInt(150)},
	}
	unbalancedRepo := &covR2DatedBalanceRepo{
		covFullRepo: unbalancedFixture.repo,
		opening:     openingBalances,
		closing:     closingBalances,
		cutoff:      unbalancedFixture.start,
	}
	if _, err := NewCashFlowEngine(unbalancedRepo).GenerateWithRequest(CashFlowRequest{
		StartDate: unbalancedFixture.start, EndDate: unbalancedFixture.end, Currency: "USD",
	}); !errors.Is(err, ErrUnbalancedCashFlow) {
		t.Fatalf("unbalanced cash flow error = %v", err)
	}
}

func TestCoverageR2GenerateDirectBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	engine := NewCashFlowEngine(fixture.repo)
	cashAccounts := map[uuid.UUID]masterdata.Account{
		fixture.ids["cash"]: fixture.repo.accounts[0],
	}
	request := CashFlowRequest{
		StartDate: fixture.start, EndDate: fixture.end, Currency: "USD", Method: CashFlowMethodDirect,
	}

	fixture.repo.listPostedErr = errors.New("ledger offline")
	if err := engine.generateDirect(&CashFlow{}, request, cashAccounts); !errors.Is(err, fixture.repo.listPostedErr) {
		t.Fatalf("direct entries error = %v", err)
	}
	fixture.repo.listPostedErr = nil

	lines := covR2CashLines(t, fixture)
	classifications := make(map[uuid.UUID]CashFlowTransactionClassification, len(lines))
	activities := []CashFlowActivity{
		CashFlowActivityOperating, CashFlowActivityInvesting, CashFlowActivityFinancing,
	}
	for i, line := range lines {
		classification := CashFlowTransactionClassification{
			Activity: activities[i%len(activities)], Label: "label", Code: "CODE",
		}
		switch i % 3 {
		case 0:
			classification.Label = "  operating receipt  "
			classification.Code = "  CASH_IN  "
		case 1:
			classification.Label = " "
			classification.Code = "  CASH_OUT  "
		case 2:
			classification.Label = " "
			classification.Code = " "
		}
		classifications[line.ID] = classification
	}
	request.Transactions = classifications
	report := &CashFlow{}
	if err := engine.generateDirect(report, request, cashAccounts); err != nil {
		t.Fatalf("direct report = %v", err)
	}
	if len(report.OperatingActivities.Lines) == 0 || len(report.InvestingActivities.Lines) == 0 ||
		len(report.FinancingActivities.Lines) == 0 {
		t.Fatalf("direct activity lines = %+v", report)
	}
	for _, line := range append(append([]CashFlowLine(nil), report.OperatingActivities.Lines...),
		append(report.InvestingActivities.Lines, report.FinancingActivities.Lines...)...) {
		if line.Label == "" || line.Code == "" {
			t.Fatalf("direct label/code fallback = %+v", line)
		}
	}

	missing := request
	missing.Transactions = nil
	if err := engine.generateDirect(&CashFlow{}, missing, cashAccounts); !errors.Is(err, ErrCashFlowTransactionClassificationRequired) {
		t.Fatalf("missing classification error = %v", err)
	}

	invalidActivity := request
	invalidActivity.Transactions = map[uuid.UUID]CashFlowTransactionClassification{
		lines[0].ID: {Activity: "unknown", Label: "label", Code: "code"},
	}
	if err := engine.generateDirect(&CashFlow{}, invalidActivity, cashAccounts); !errors.Is(err, ErrCashFlowTransactionClassificationRequired) {
		t.Fatalf("invalid classification error = %v", err)
	}

	rateFixture := covFixtureWithBase(t)
	rateEntry := covR2EurCashEntry(t, rateFixture, rateFixture.start.Add(5*24*time.Hour))
	rateFixture.repo.entries = append(rateFixture.repo.entries, rateEntry)
	rateRequest := request
	rateRequest.Transactions = map[uuid.UUID]CashFlowTransactionClassification{
		rateEntry.Lines[0].ID: {Activity: CashFlowActivityOperating, Label: "fx", Code: "FX"},
	}
	if err := NewCashFlowEngine(rateFixture.repo).generateDirect(&CashFlow{}, rateRequest, cashAccountsForFixture(rateFixture)); err == nil {
		t.Fatal("expected direct translation rate error")
	}

	openingEntry := covEntry(t, fixture.companyID, fixture.start,
		covLine(t, fixture.companyID, fixture.ids["cash"], "10", "0", "USD"),
		covLine(t, fixture.companyID, fixture.ids["capital"], "0", "10", "USD"))
	openingEntry.Classification = posting.EntryClassOpening
	openingFixture := covFixtureWithBase(t)
	openingFixture.repo.entries = []posting.JournalEntry{openingEntry}
	openingAccounts := map[uuid.UUID]masterdata.Account{
		openingFixture.ids["cash"]: openingFixture.repo.accounts[0],
	}
	if err := NewCashFlowEngine(openingFixture.repo).generateDirect(&CashFlow{}, request, openingAccounts); err != nil {
		t.Fatalf("opening entry skip = %v", err)
	}
}

func cashAccountsForFixture(fixture covFixture) map[uuid.UUID]masterdata.Account {
	return map[uuid.UUID]masterdata.Account{fixture.ids["cash"]: fixture.repo.accounts[0]}
}
