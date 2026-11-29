package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/storage"
)

type cfFixture struct {
	driver    *Driver
	ctx       context.Context
	companyID types.CompanyID
	journalID types.JournalID
	accountID types.AccountID
	yearID    types.FiscalYearID
	periodID  types.FiscalPeriodID
}

func cfSeed(t *testing.T) cfFixture {
	t.Helper()
	d := p2MemoryDriver(t)
	ctx := context.Background()
	f := cfFixture{
		driver:    d,
		ctx:       ctx,
		companyID: types.NewCompanyID(),
		journalID: types.NewJournalID(),
		accountID: types.NewAccountID(),
		yearID:    types.NewFiscalYearID(),
		periodID:  types.NewFiscalPeriodID(),
	}
	ctx = storage.WithCompanyContext(ctx, f.companyID)
	f.ctx = ctx
	if err := d.CreateCompany(ctx, masterdata.Company{
		ID: f.companyID, Code: "CF-01", LegalName: "Final Coverage Co",
		FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true,
	}); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	if err := d.CreateJournal(ctx, masterdata.Journal{ID: f.journalID, CompanyID: f.companyID, Code: "GEN", Name: "General"}); err != nil {
		t.Fatalf("seed journal: %v", err)
	}
	if err := d.CreateAccount(ctx, masterdata.Account{
		ID: f.accountID, CompanyID: f.companyID, Code: "1000", Name: "Cash",
		Type: masterdata.AccountTypeAsset, NormalBalance: masterdata.NormalBalanceDebit,
		Currency: "USD", IsActive: true, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	if err := d.CreateFiscalYear(ctx, masterdata.FiscalYear{
		ID: f.yearID, CompanyID: f.companyID, Name: "FY26",
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), State: masterdata.FiscalYearOpen,
	}); err != nil {
		t.Fatalf("seed fiscal year: %v", err)
	}
	if err := d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{
		ID: f.periodID, CompanyID: f.companyID, FiscalYearID: f.yearID, Number: 1, Name: "Jan",
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		State:     masterdata.PeriodOpen, Type: masterdata.FiscalPeriodTypeNormal,
	}); err != nil {
		t.Fatalf("seed fiscal period: %v", err)
	}
	return f
}

func cfRequireErr(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected an error", name)
	}
}

func TestCoverageFinalCompanyAndJournalErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())

	cfRequireErr(t, "CreateCompany zero id", d.CreateCompany(ctx, masterdata.Company{Code: "BAD"}))

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.CreateCompany(ctx, masterdata.Company{ID: types.NewCompanyID(), Code: "RO"}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateCompany = %v", err)
	}

	cfRequireErr(t, "duplicate company id", d.CreateCompany(ctx, masterdata.Company{ID: f.companyID, Code: "OTHER"}))
	cfRequireErr(t, "duplicate company code", d.CreateCompany(ctx, masterdata.Company{ID: types.NewCompanyID(), Code: strings.ToLower("CF-01")}))
	if _, err := d.GetCompany(otherCtx, f.companyID); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("GetCompany scope mismatch = %v", err)
	}
	if _, err := d.GetCompany(ctx, types.NewCompanyID()); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("GetCompany missing = %v", err)
	}

	cfRequireErr(t, "CreateJournal zero id", d.CreateJournal(ctx, masterdata.Journal{CompanyID: f.companyID, Code: "J", Name: "J"}))
	cfRequireErr(t, "CreateJournal blank code", d.CreateJournal(ctx, masterdata.Journal{ID: types.NewJournalID(), CompanyID: f.companyID, Code: "  ", Name: "J"}))
	cfRequireErr(t, "CreateJournal long name", d.CreateJournal(ctx, masterdata.Journal{ID: types.NewJournalID(), CompanyID: f.companyID, Code: "J", Name: strings.Repeat("x", 101)}))
	if err := ro.CreateJournal(ctx, masterdata.Journal{ID: types.NewJournalID(), CompanyID: f.companyID, Code: "RO", Name: "RO"}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateJournal = %v", err)
	}
	cfRequireErr(t, "CreateJournal unknown company", d.CreateJournal(ctx, masterdata.Journal{ID: types.NewJournalID(), CompanyID: types.NewCompanyID(), Code: "J", Name: "J"}))
	cfRequireErr(t, "duplicate journal code", d.CreateJournal(ctx, masterdata.Journal{ID: types.NewJournalID(), CompanyID: f.companyID, Code: "GEN", Name: "Other"}))
	cfRequireErr(t, "duplicate journal id", d.CreateJournal(ctx, masterdata.Journal{ID: f.journalID, CompanyID: f.companyID, Code: "OTHER", Name: "Other"}))

	if _, err := d.GetJournalByCode(otherCtx, f.companyID, "GEN"); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByCode scope mismatch = %v", err)
	}
	if _, err := d.GetJournalByCode(ctx, types.NewCompanyID(), "GEN"); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByCode missing map = %v", err)
	}
	if _, err := d.GetJournalByCode(ctx, f.companyID, "MISSING"); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByCode missing code = %v", err)
	}

	if _, err := d.GetJournalByID(ctx, types.CompanyID{}, f.journalID); !errors.Is(err, masterdata.ErrInvalidJournal) {
		t.Fatalf("GetJournalByID invalid company = %v", err)
	}
	if _, err := d.GetJournalByID(ctx, f.companyID, types.JournalID{}); !errors.Is(err, masterdata.ErrInvalidJournal) {
		t.Fatalf("GetJournalByID invalid journal = %v", err)
	}
	if _, err := d.GetJournalByID(otherCtx, f.companyID, f.journalID); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByID scope mismatch = %v", err)
	}
	if _, err := d.GetJournalByID(ctx, types.NewCompanyID(), f.journalID); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByID missing map = %v", err)
	}
	if _, err := d.GetJournalByID(ctx, f.companyID, types.NewJournalID()); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByID missing id = %v", err)
	}
}

func TestCoverageFinalAccountAndFiscalErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())

	cfRequireErr(t, "CreateAccount zero id", d.CreateAccount(ctx, masterdata.Account{CompanyID: f.companyID, Code: "A", Name: "A"}))
	cfRequireErr(t, "CreateAccount blank code", d.CreateAccount(ctx, masterdata.Account{ID: types.NewAccountID(), CompanyID: f.companyID, Code: " ", Name: "A"}))
	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.CreateAccount(ctx, masterdata.Account{ID: types.NewAccountID(), CompanyID: f.companyID, Code: "RO", Name: "RO"}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateAccount = %v", err)
	}
	cfRequireErr(t, "CreateAccount unknown company", d.CreateAccount(ctx, masterdata.Account{ID: types.NewAccountID(), CompanyID: types.NewCompanyID(), Code: "A", Name: "A"}))
	cfRequireErr(t, "duplicate account id", d.CreateAccount(ctx, masterdata.Account{ID: f.accountID, CompanyID: f.companyID, Code: "OTHER", Name: "Other"}))
	cfRequireErr(t, "duplicate account code", d.CreateAccount(ctx, masterdata.Account{ID: types.NewAccountID(), CompanyID: f.companyID, Code: "1000", Name: "Other"}))

	if _, err := d.GetAccount(ctx, types.NewCompanyID(), f.accountID); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccount missing map = %v", err)
	}
	if _, err := d.GetAccount(ctx, f.companyID, types.NewAccountID()); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccount missing id = %v", err)
	}
	if _, err := d.GetAccountByCode(otherCtx, f.companyID, "1000"); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountByCode scope mismatch = %v", err)
	}
	if _, err := d.GetAccountByCode(ctx, types.NewCompanyID(), "1000"); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountByCode missing map = %v", err)
	}
	if _, err := d.GetAccountByCode(ctx, f.companyID, "9999"); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountByCode missing code = %v", err)
	}
	if children, err := d.HasAccountChildren(ctx, types.NewCompanyID(), f.accountID); err != nil || children {
		t.Fatalf("HasAccountChildren missing map = %v, %v", children, err)
	}

	cfRequireErr(t, "CreateFiscalYear zero id", d.CreateFiscalYear(ctx, masterdata.FiscalYear{CompanyID: f.companyID}))
	if err := ro.CreateFiscalYear(ctx, masterdata.FiscalYear{ID: types.NewFiscalYearID(), CompanyID: f.companyID}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateFiscalYear = %v", err)
	}
	cfRequireErr(t, "CreateFiscalYear unknown company", d.CreateFiscalYear(ctx, masterdata.FiscalYear{ID: types.NewFiscalYearID(), CompanyID: types.NewCompanyID()}))
	cfRequireErr(t, "duplicate fiscal year", d.CreateFiscalYear(ctx, masterdata.FiscalYear{ID: f.yearID, CompanyID: f.companyID}))
	if _, err := d.GetFiscalYear(ctx, types.NewCompanyID(), f.yearID); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("GetFiscalYear missing map = %v", err)
	}
	if _, err := d.GetFiscalYear(ctx, f.companyID, types.NewFiscalYearID()); !errors.Is(err, masterdata.ErrFiscalYearNotFound) {
		t.Fatalf("GetFiscalYear missing id = %v", err)
	}

	cfRequireErr(t, "CreateFiscalPeriod zero id", d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{CompanyID: f.companyID}))
	if err := ro.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{ID: types.NewFiscalPeriodID(), CompanyID: f.companyID}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateFiscalPeriod = %v", err)
	}
	cfRequireErr(t, "CreateFiscalPeriod unknown company", d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{ID: types.NewFiscalPeriodID(), CompanyID: types.NewCompanyID()}))
	cfRequireErr(t, "duplicate fiscal period", d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{ID: f.periodID, CompanyID: f.companyID}))
	if _, err := d.GetFiscalPeriod(ctx, types.NewCompanyID(), f.periodID); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetFiscalPeriod missing map = %v", err)
	}
	if _, err := d.GetFiscalPeriod(ctx, f.companyID, types.NewFiscalPeriodID()); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetFiscalPeriod missing id = %v", err)
	}

	if _, err := d.GetPeriodForDate(otherCtx, f.companyID, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodForDate scope mismatch = %v", err)
	}
	if _, err := d.GetPeriodForDate(ctx, types.NewCompanyID(), time.Now()); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodForDate missing map = %v", err)
	}
	if _, err := d.GetPeriodForDate(ctx, f.companyID, time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodForDate outside range = %v", err)
	}
	if _, err := d.GetPeriodByNumber(otherCtx, f.companyID, f.yearID, 1); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodByNumber scope mismatch = %v", err)
	}
	if _, err := d.GetPeriodByNumber(ctx, types.NewCompanyID(), f.yearID, 1); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodByNumber missing map = %v", err)
	}
	if _, err := d.GetPeriodByNumber(ctx, f.companyID, f.yearID, 99); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodByNumber no match = %v", err)
	}
}

func TestCoverageFinalAccountVersionErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	version := masterdata.Account{
		ID: f.accountID, CompanyID: f.companyID, Code: "1000-A", Name: "Cash A",
		EffectiveFrom: start, EffectiveTo: timePtr(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)),
	}
	cfRequireErr(t, "SaveAccountVersion zero id", d.SaveAccountVersion(ctx, masterdata.Account{CompanyID: f.companyID, EffectiveFrom: start}))
	cfRequireErr(t, "SaveAccountVersion zero company", d.SaveAccountVersion(ctx, masterdata.Account{ID: f.accountID, EffectiveFrom: start}))
	if err := d.SaveAccountVersion(ctx, masterdata.Account{ID: f.accountID, CompanyID: f.companyID}); !errors.Is(err, masterdata.ErrInvalidEffectiveRange) {
		t.Fatalf("SaveAccountVersion invalid range = %v", err)
	}
	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.SaveAccountVersion(ctx, version); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only SaveAccountVersion = %v", err)
	}
	unknownCompany := version
	unknownCompany.CompanyID = types.NewCompanyID()
	if err := d.SaveAccountVersion(ctx, unknownCompany); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("SaveAccountVersion unknown company = %v", err)
	}
	unknownAccount := version
	unknownAccount.ID = types.NewAccountID()
	if err := d.SaveAccountVersion(ctx, unknownAccount); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("SaveAccountVersion unknown account = %v", err)
	}

	if err := d.SaveAccountVersion(ctx, version); err != nil {
		t.Fatalf("SaveAccountVersion first: %v", err)
	}
	// Newest snapshot rewrites the base row and its code index.
	if got, err := d.GetAccountByCode(ctx, f.companyID, "1000-A"); err != nil || got.ID != f.accountID || got.Name != "Cash A" {
		t.Fatalf("renamed version not indexed: %+v, %v", got, err)
	}
	if _, err := d.GetAccountByCode(ctx, f.companyID, "1000"); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("old account code still indexed: %v", err)
	}
	// A second disjoint version forces the effective-date sort comparator.
	laterVersion := masterdata.Account{
		ID: f.accountID, CompanyID: f.companyID, Code: "1000-C", Name: "Cash C",
		EffectiveFrom: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
	}
	if err := d.SaveAccountVersion(ctx, laterVersion); err != nil {
		t.Fatalf("SaveAccountVersion second version: %v", err)
	}
	overlapping := masterdata.Account{
		ID: f.accountID, CompanyID: f.companyID, Code: "1000-B", Name: "Cash B",
		EffectiveFrom: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	}
	if err := d.SaveAccountVersion(ctx, overlapping); !errors.Is(err, masterdata.ErrAccountVersionOverlap) {
		t.Fatalf("SaveAccountVersion overlap = %v", err)
	}

	if _, err := d.GetAccountAsOf(otherCtx, f.companyID, f.accountID, start); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountAsOf scope mismatch = %v", err)
	}
	if _, err := d.GetAccountAsOf(ctx, f.companyID, f.accountID, time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("GetAccountAsOf before version: %v", err)
	}
	if _, err := d.GetAccountAsOf(ctx, f.companyID, f.accountID, time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("GetAccountAsOf after version: %v", err)
	}
	if _, err := d.GetAccountAsOf(ctx, f.companyID, types.NewAccountID(), start); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountAsOf unknown account = %v", err)
	}
}

func TestCoverageFinalMissingMapsAtActiveCompany(t *testing.T) {
	// Point the tenant binding at a company that has no subordinate maps so
	// lookups pass the scope guard and reach the "map not provisioned" branch.
	d := p2MemoryDriver(t)
	ctx := context.Background()
	companyID := types.NewCompanyID()
	d.primaryCompanyID = companyID

	if _, err := d.GetCompany(ctx, companyID); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("GetCompany missing primary company = %v", err)
	}
	if _, err := d.GetJournalByCode(ctx, companyID, "GEN"); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByCode missing map = %v", err)
	}
	if _, err := d.GetJournalByID(ctx, companyID, types.NewJournalID()); !errors.Is(err, masterdata.ErrJournalNotFound) {
		t.Fatalf("GetJournalByID missing map = %v", err)
	}
	if _, err := d.GetAccountByCode(ctx, companyID, "1000"); !errors.Is(err, masterdata.ErrAccountNotFound) {
		t.Fatalf("GetAccountByCode missing map = %v", err)
	}
	if _, err := d.GetPeriodForDate(ctx, companyID, time.Now()); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodForDate missing map = %v", err)
	}
	if _, err := d.GetPeriodByNumber(ctx, companyID, types.NewFiscalYearID(), 1); !errors.Is(err, masterdata.ErrPeriodNotFound) {
		t.Fatalf("GetPeriodByNumber missing map = %v", err)
	}
}

func TestCoverageFinalCostCenterAndDimensionErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	otherCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())
	centerID := types.NewCostCenterID()
	parentID := types.NewCostCenterID()
	center := masterdata.CostCenter{ID: centerID, CompanyID: f.companyID, Code: "CC-1", Name: "HQ", Active: true}

	cfRequireErr(t, "CreateCostCenter invalid", d.CreateCostCenter(ctx, masterdata.CostCenter{CompanyID: f.companyID, Code: "CC", Name: "CC"}))
	cfRequireErr(t, "CreateCostCenter cycle", d.CreateCostCenter(ctx, masterdata.CostCenter{ID: centerID, CompanyID: f.companyID, ParentID: &centerID, Code: "CC", Name: "CC"}))
	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.CreateCostCenter(ctx, center); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateCostCenter = %v", err)
	}
	unknownCompany := center
	unknownCompany.CompanyID = types.NewCompanyID()
	if err := d.CreateCostCenter(ctx, unknownCompany); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("CreateCostCenter unknown company = %v", err)
	}
	missingParent := center
	missingParent.ParentID = &parentID
	if err := d.CreateCostCenter(ctx, missingParent); !errors.Is(err, masterdata.ErrInvalidCostCenter) {
		t.Fatalf("CreateCostCenter missing parent = %v", err)
	}
	if err := d.CreateCostCenter(ctx, center); err != nil {
		t.Fatalf("CreateCostCenter seed: %v", err)
	}
	cfRequireErr(t, "duplicate cost center id", d.CreateCostCenter(ctx, masterdata.CostCenter{ID: centerID, CompanyID: f.companyID, Code: "CC-2", Name: "HQ2", Active: true}))
	cfRequireErr(t, "duplicate cost center code", d.CreateCostCenter(ctx, masterdata.CostCenter{ID: types.NewCostCenterID(), CompanyID: f.companyID, Code: strings.ToLower("CC-1"), Name: "HQ2", Active: true}))
	if _, err := d.GetCostCenterForCompany(otherCtx, f.companyID, centerID); !errors.Is(err, masterdata.ErrInvalidCostCenter) {
		t.Fatalf("GetCostCenterForCompany scope mismatch = %v", err)
	}
	if _, err := d.GetCostCenterForCompany(ctx, f.companyID, types.NewCostCenterID()); !errors.Is(err, masterdata.ErrInvalidCostCenter) {
		t.Fatalf("GetCostCenterForCompany missing = %v", err)
	}

	dimensionID := types.NewProjectID()
	value := masterdata.AnalyticalDimensionValue{ID: dimensionID, CompanyID: f.companyID, Kind: masterdata.DimensionProject, Code: "PRJ-1", Name: "Project 1", Active: true}
	cfRequireErr(t, "CreateAnalyticalDimensionValue invalid", d.CreateAnalyticalDimensionValue(ctx, masterdata.AnalyticalDimensionValue{CompanyID: f.companyID, Kind: masterdata.DimensionProject, Code: "P", Name: "P"}))
	cfRequireErr(t, "CreateAnalyticalDimensionValue invalid kind", d.CreateAnalyticalDimensionValue(ctx, masterdata.AnalyticalDimensionValue{ID: types.NewProjectID(), CompanyID: f.companyID, Kind: "bogus", Code: "P", Name: "P"}))
	if err := ro.CreateAnalyticalDimensionValue(ctx, value); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CreateAnalyticalDimensionValue = %v", err)
	}
	unknownDimCompany := value
	unknownDimCompany.CompanyID = types.NewCompanyID()
	if err := d.CreateAnalyticalDimensionValue(ctx, unknownDimCompany); !errors.Is(err, masterdata.ErrCompanyNotFound) {
		t.Fatalf("CreateAnalyticalDimensionValue unknown company = %v", err)
	}
	if err := d.CreateAnalyticalDimensionValue(ctx, value); err != nil {
		t.Fatalf("CreateAnalyticalDimensionValue seed: %v", err)
	}
	cfRequireErr(t, "duplicate dimension id", d.CreateAnalyticalDimensionValue(ctx, masterdata.AnalyticalDimensionValue{ID: dimensionID, CompanyID: f.companyID, Kind: masterdata.DimensionProject, Code: "PRJ-2", Name: "Other", Active: true}))
	cfRequireErr(t, "duplicate dimension code", d.CreateAnalyticalDimensionValue(ctx, masterdata.AnalyticalDimensionValue{ID: types.NewProjectID(), CompanyID: f.companyID, Kind: masterdata.DimensionProject, Code: strings.ToLower("PRJ-1"), Name: "Other", Active: true}))
	if _, err := d.GetAnalyticalDimensionForCompany(otherCtx, f.companyID, masterdata.DimensionProject, dimensionID.String()); !errors.Is(err, masterdata.ErrInvalidAnalyticalDimension) {
		t.Fatalf("GetAnalyticalDimensionForCompany scope mismatch = %v", err)
	}
	if _, err := d.GetAnalyticalDimensionForCompany(ctx, f.companyID, masterdata.DimensionSegment, dimensionID.String()); !errors.Is(err, masterdata.ErrInvalidAnalyticalDimension) {
		t.Fatalf("GetAnalyticalDimensionForCompany wrong kind = %v", err)
	}
	if _, err := d.GetAnalyticalDimensionForCompany(ctx, f.companyID, masterdata.DimensionProject, "missing"); !errors.Is(err, masterdata.ErrInvalidAnalyticalDimension) {
		t.Fatalf("GetAnalyticalDimensionForCompany missing = %v", err)
	}
}
