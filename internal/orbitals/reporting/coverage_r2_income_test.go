package reporting

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/masterdata"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/valuation"
	posting "github.com/osmai4603-collab/accounting_engine/internal/orbitals/postingcompat"
	"github.com/shopspring/decimal"
)

type covR2RateRepo struct{ *covFullRepo }

func (r *covR2RateRepo) GetRate(
	_ context.Context, _ valuation.RateType, _, _ string, asOf time.Time,
) (decimal.Decimal, error) {
	return covR2RateAt(asOf)
}

func (r *covR2RateRepo) GetRateForCompany(
	_ context.Context, _ uuid.UUID, _, _ string, asOf time.Time,
) (decimal.Decimal, error) {
	return covR2RateAt(asOf)
}

func (r *covR2RateRepo) GetRateOfTypeForCompany(
	_ context.Context, _ uuid.UUID, _ valuation.RateType, _, _ string, asOf time.Time,
) (decimal.Decimal, error) {
	return covR2RateAt(asOf)
}

func covR2Rate() (decimal.Decimal, error) {
	return decimal.RequireFromString("1.111111111111111111"), nil
}

func covR2RateAt(asOf time.Time) (decimal.Decimal, error) {
	if asOf.Before(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		return decimal.NewFromInt(1), nil
	}
	return covR2Rate()
}

func covR2ForeignEntry(t *testing.T, fixture covFixture, date time.Time, amount string) posting.JournalEntry {
	t.Helper()
	entry := covEntry(t, fixture.companyID, date,
		covLine(t, fixture.companyID, fixture.ids["ar"], "1", "0", "USD"),
		covLine(t, fixture.companyID, fixture.ids["revenue"], "0", "1", "USD"))
	debit := covMoney(t, amount, "EUR")
	zero := covMoney(t, "0", "EUR")
	entry.TransactionCurrency = "EUR"
	entry.Lines[0].Debit, entry.Lines[0].Credit = zero, zero
	entry.Lines[0].FunctionalDebit, entry.Lines[0].FunctionalCredit = debit, zero
	entry.Lines[0].TransactionAmount, entry.Lines[0].TransactionCurrency = debit, "EUR"
	entry.Lines[1].Debit, entry.Lines[1].Credit = zero, zero
	entry.Lines[1].FunctionalDebit, entry.Lines[1].FunctionalCredit = zero, debit
	entry.Lines[1].TransactionAmount, entry.Lines[1].TransactionCurrency = debit, "EUR"
	return entry
}

func TestCoverageR2IncomeStatementGenerateBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	engine := NewIncomeStatementEngine(fixture.repo)

	fixture.repo.listAccountsErr = errors.New("accounts offline")
	if _, err := engine.Generate(fixture.start, fixture.end, "USD"); !errors.Is(err, fixture.repo.listAccountsErr) {
		t.Fatalf("accounts error = %v", err)
	}
	fixture.repo.listAccountsErr = nil

	fixture.repo.listPostedErr = errors.New("entries offline")
	if _, err := engine.Generate(fixture.start, fixture.end, "USD"); !errors.Is(err, fixture.repo.listPostedErr) {
		t.Fatalf("balances error = %v", err)
	}
	fixture.repo.listPostedErr = nil

	invalid := covAccount(fixture.companyID, uuid.New(), "9000", "Bad revenue",
		masterdata.AccountTypeIncome, masterdata.SubClassOperatingRevenue)
	invalid.IFRSCategory = "invalid-category"
	fixture.repo.accounts = append(fixture.repo.accounts, invalid)
	if _, err := engine.Generate(fixture.start, fixture.end, "USD"); !errors.Is(err, ErrIFRSClassificationRequired) {
		t.Fatalf("IFRS category error = %v", err)
	}
	fixture.repo.accounts = fixture.repo.accounts[:len(fixture.repo.accounts)-1]

	translatedFixture := covFixtureWithBase(t)
	translatedFixture.repo.accounts = append(translatedFixture.repo.accounts, []masterdata.Account{
		covAccount(translatedFixture.companyID, uuid.New(), "4100", "Foreign revenue",
			masterdata.AccountTypeIncome, masterdata.SubClassOperatingRevenue),
		covAccount(translatedFixture.companyID, uuid.New(), "5100", "Foreign expense",
			masterdata.AccountTypeExpense, masterdata.SubClassCostOfSales),
	}...)
	translatedFixture.repo.entries = append(translatedFixture.repo.entries,
		covR2ForeignEntry(t, translatedFixture, translatedFixture.start.Add(-48*time.Hour), "100"),
		covR2ForeignEntry(t, translatedFixture, translatedFixture.start.AddDate(0, 0, 5), "90"),
		covR2ForeignEntry(t, translatedFixture, translatedFixture.start.AddDate(0, 0, 6), "10"))
	translatedRepo := &covR2RateRepo{covFullRepo: translatedFixture.repo}
	statement, err := NewIncomeStatementEngine(translatedRepo).Generate(
		translatedFixture.start, translatedFixture.end, "USD")
	if err != nil {
		t.Fatalf("translated income statement = %v", err)
	}
	if statement.Currency != "USD" || statement.Revenue.IsZero() {
		t.Fatalf("translated totals = %+v", statement)
	}

	missingRateFixture := covFixtureWithBase(t)
	missingRateFixture.repo.entries = append(missingRateFixture.repo.entries,
		covR2ForeignEntry(t, missingRateFixture, missingRateFixture.start.AddDate(0, 0, 5), "90"))
	if _, err := NewIncomeStatementEngine(missingRateFixture.repo).Generate(
		missingRateFixture.start, missingRateFixture.end, "USD"); err == nil {
		t.Fatal("expected translation reserve error")
	}
}

func TestCoverageR2StaticTaxonomyBalanceReaderContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := staticTaxonomyBalanceReader{}
	if _, err := reader.GetPeriodBalances(ctx, uuid.New(), uuid.New(), "USD"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled reader error = %v", err)
	}
}
