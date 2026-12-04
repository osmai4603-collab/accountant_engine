package ifrs9

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func TestR2VersionedExposureEAD(t *testing.T) {
	eadOnly := VersionedExposure{EAD: measurementMoney(t, "1000")}
	ead, err := versionedExposureEAD(eadOnly, "USD")
	if err != nil || !ead.Amount().Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("EAD-only exposure = %+v, %v", ead, err)
	}

	ledgerOnly := VersionedExposure{LedgerBalance: measurementMoney(t, "1000")}
	if _, err := versionedExposureEAD(ledgerOnly, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("ledger without commitments = %v, want ErrInvalidVersionedInput", err)
	}
	commitmentsOnly := VersionedExposure{UndrawnCommitments: measurementMoney(t, "100")}
	if _, err := versionedExposureEAD(commitmentsOnly, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("commitments without ledger = %v, want ErrInvalidVersionedInput", err)
	}

	full := VersionedExposure{
		LedgerBalance: measurementMoney(t, "900"), UndrawnCommitments: measurementMoney(t, "100"),
	}
	ead, err = versionedExposureEAD(full, "USD")
	if err != nil || !ead.Amount().Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("full exposure EAD = %+v, %v", ead, err)
	}
	mismatch := full
	mismatch.LedgerBalance = mustMoney(t, "900", "EUR")
	if _, err := versionedExposureEAD(mismatch, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("ledger currency mismatch = %v, want ErrInvalidVersionedInput", err)
	}
	mismatch = full
	mismatch.UndrawnCommitments = mustMoney(t, "100", "EUR")
	if _, err := versionedExposureEAD(mismatch, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("commitments currency mismatch = %v, want ErrInvalidVersionedInput", err)
	}
	negative := full
	negative.LedgerBalance, _ = types.NewMoney(decimal.NewFromInt(-1), "USD")
	if _, err := versionedExposureEAD(negative, "USD"); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("negative ledger balance = %v, want ErrInvalidGeneralExposure", err)
	}
	mismatch = full
	mismatch.EAD = measurementMoney(t, "999")
	if _, err := versionedExposureEAD(mismatch, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("EAD mismatch = %v, want ErrInvalidVersionedInput", err)
	}
	wrongCurrencyEAD := VersionedExposure{EAD: mustMoney(t, "1000", "EUR")}
	if _, err := versionedExposureEAD(wrongCurrencyEAD, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("wrong EAD currency = %v, want ErrInvalidVersionedInput", err)
	}
	negativeEAD := VersionedExposure{EAD: mustMoney(t, "-1", "USD")}
	if _, err := versionedExposureEAD(negativeEAD, "USD"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("negative EAD = %v, want ErrInvalidVersionedInput", err)
	}
}

func TestR2ValidateVersionedInputBranches(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*VersionedECLInput)
		want   error
	}{
		{name: "missing evaluation date", mutate: func(in *VersionedECLInput) { in.EvaluationDate = time.Time{} }, want: ErrInvalidVersionedInput},
		{name: "blank model version", mutate: func(in *VersionedECLInput) { in.ModelVersion = " " }, want: ErrInvalidVersionedInput},
		{name: "blank source id", mutate: func(in *VersionedECLInput) { in.SourceDataID = " " }, want: ErrInvalidVersionedInput},
		{name: "bad source hash", mutate: func(in *VersionedECLInput) { in.SourceDataHash = "bad" }, want: ErrInvalidVersionedInput},
		{name: "bad discount method", mutate: func(in *VersionedECLInput) { in.DiscountMethod = "other" }, want: ErrInvalidVersionedInput},
		{name: "no scenarios", mutate: func(in *VersionedECLInput) { in.Scenarios = nil }, want: ErrInvalidVersionedInput},
		{name: "no exposures", mutate: func(in *VersionedECLInput) { in.Exposures = nil }, want: ErrInvalidVersionedInput},
		{name: "negative total allowance", mutate: func(in *VersionedECLInput) {
			in.ExistingAllowance, _ = types.NewMoney(decimal.NewFromInt(-1), "USD")
		}, want: ErrInvalidVersionedInput},
		{name: "sub-minor-unit total allowance", mutate: func(in *VersionedECLInput) {
			in.ExistingAllowance, _ = types.NewMoney(decimal.RequireFromString("100.001"), "USD")
		}, want: ErrInvalidVersionedInput},
		{name: "blank assumption name", mutate: func(in *VersionedECLInput) { in.Assumptions[4].Name = " " }, want: ErrInvalidVersionedInput},
		{name: "blank assumption value", mutate: func(in *VersionedECLInput) { in.Assumptions[4].Value = " " }, want: ErrInvalidVersionedInput},
		{name: "duplicate assumption", mutate: func(in *VersionedECLInput) {
			in.Assumptions = append(in.Assumptions, NamedAssumption{Name: "stage1_horizon", Value: "12 months"})
		}, want: ErrInvalidVersionedInput},
		{name: "wrong required assumption", mutate: func(in *VersionedECLInput) { in.Assumptions[0].Value = "24 months" }, want: ErrInvalidVersionedInput},
		{name: "missing required assumption", mutate: func(in *VersionedECLInput) { in.Assumptions = in.Assumptions[:3] }, want: ErrInvalidVersionedInput},
		{name: "blank scenario name", mutate: func(in *VersionedECLInput) { in.Scenarios[0].Name = " " }, want: ErrInvalidVersionedInput},
		{name: "duplicate scenario", mutate: func(in *VersionedECLInput) {
			in.Scenarios = append(in.Scenarios, VersionedScenario{Name: "base", Weight: decimal.Zero})
		}, want: ErrInvalidVersionedInput},
		{name: "negative scenario weight", mutate: func(in *VersionedECLInput) {
			in.Scenarios[0].Weight = decimal.NewFromInt(-1)
		}, want: ErrInvalidVersionedInput},
		{name: "nil exposure id", mutate: func(in *VersionedECLInput) { in.Exposures[0].ID = uuid.Nil }, want: ErrInvalidVersionedInput},
		{name: "exposure allowance currency mismatch", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ExistingAllowance = mustMoney(t, "60", "EUR")
		}, want: ErrInvalidVersionedInput},
		{name: "negative exposure allowance", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ExistingAllowance, _ = types.NewMoney(decimal.NewFromInt(-1), "USD")
		}, want: ErrInvalidVersionedInput},
		{name: "sub-minor-unit exposure allowance", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ExistingAllowance, _ = types.NewMoney(decimal.RequireFromString("60.001"), "USD")
		}, want: ErrInvalidVersionedInput},
		{name: "zero remaining life", mutate: func(in *VersionedECLInput) { in.Exposures[0].RemainingLife = 0 }, want: ErrInvalidVersionedInput},
		{name: "effective rate lower bound", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].EffectiveInterestRate = decimal.NewFromInt(-1)
		}, want: ErrInvalidVersionedInput},
		{name: "invalid LGD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].LGD = decimal.RequireFromString("1.1")
		}, want: ErrInvalidVersionedInput},
		{name: "invalid classification", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].Classification.SPPIAssessmentReference = " "
		}, want: ErrInvalidVersionedInput},
		{name: "FVTPL exposure", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].Classification.MeasurementCategory = FVTPL
		}, want: ErrECLNotApplicable},
		{name: "invalid EAD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].LedgerBalance = types.Money{}
			in.Exposures[0].UndrawnCommitments = types.Money{}
			in.Exposures[0].EAD = mustMoney(t, "1", "EUR")
		}, want: ErrInvalidVersionedInput},
		{name: "duplicate exposure", mutate: func(in *VersionedECLInput) {
			in.Exposures[1].ID = in.Exposures[0].ID
		}, want: ErrInvalidVersionedInput},
		{name: "invalid stage evidence", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].StageEvidence.DaysPastDue = -1
		}, want: ErrInvalidStageTransition},
		{name: "invalid 12-month PD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ScenarioPDs[0].PD12Month = decimal.NewFromInt(-1)
		}, want: ErrInvalidVersionedInput},
		{name: "invalid lifetime PD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ScenarioPDs[0].PDLifetime = decimal.RequireFromString("1.1")
		}, want: ErrInvalidVersionedInput},
		{name: "duplicate scenario PD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ScenarioPDs = append(in.Exposures[0].ScenarioPDs, in.Exposures[0].ScenarioPDs[0])
		}, want: ErrInvalidVersionedInput},
		{name: "unknown scenario PD", mutate: func(in *VersionedECLInput) {
			in.Exposures[0].ScenarioPDs[0].ScenarioName = "other"
		}, want: ErrInvalidVersionedInput},
		{name: "allowance total mismatch", mutate: func(in *VersionedECLInput) {
			in.ExistingAllowance = measurementMoney(t, "101")
		}, want: ErrInvalidVersionedInput},
		{name: "unknown currency", mutate: func(in *VersionedECLInput) {
			in.ExistingAllowance, _ = types.NewMoney(decimal.Zero, "ZZZ")
			in.Exposures[0].ExistingAllowance, _ = types.NewMoney(decimal.RequireFromString("60"), "ZZZ")
			in.Exposures[1].ExistingAllowance, _ = types.NewMoney(decimal.RequireFromString("40"), "ZZZ")
			in.Exposures[0].LedgerBalance, _ = types.NewMoney(decimal.RequireFromString("900"), "ZZZ")
			in.Exposures[0].UndrawnCommitments, _ = types.NewMoney(decimal.RequireFromString("100"), "ZZZ")
			in.Exposures[1].LedgerBalance, _ = types.NewMoney(decimal.RequireFromString("400"), "ZZZ")
			in.Exposures[1].UndrawnCommitments, _ = types.NewMoney(decimal.RequireFromString("100"), "ZZZ")
		}, want: ErrInvalidVersionedInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := versionedGoldenInput(t)
			test.mutate(&input)
			if _, err := EvaluateVersionedECL(input); !errors.Is(err, test.want) {
				t.Fatalf("EvaluateVersionedECL error = %v, want %v", err, test.want)
			}
		})
	}
}

type r2RejectingPostingCap struct{}

func (r2RejectingPostingCap) LedgerPostingAvailable() bool { return true }

func (r2RejectingPostingCap) ResolveECLAccounts(context.Context, uuid.UUID, string) (ECLAccounts, error) {
	return ECLAccounts{}, errors.New("account resolution failed")
}

type r2RejectingPostingApp struct{}

func (r2RejectingPostingApp) PostECLEntry(context.Context, journal.JournalEntry, string, string) error {
	return errors.New("posting failed")
}

func TestR2PostVersionedECLBranches(t *testing.T) {
	result, err := EvaluateVersionedECL(versionedGoldenInput(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	companyID, journalID := uuid.New(), uuid.New()
	accounts := ECLAccounts{ImpairmentLoss: uuid.New(), Allowance: uuid.New()}
	cap := mockECLPostingCap{accounts: accounts, available: true}
	app := &mockECLPostingApp{}

	if _, err := PostVersionedECL(ctx, nil, app, result, companyID, journalID, "ecl_standard", "risk_officer"); !errors.Is(err, ErrECLPostingCapabilityUnavailable) {
		t.Fatalf("nil capability = %v, want ErrECLPostingCapabilityUnavailable", err)
	}
	unavailable := mockECLPostingCap{accounts: accounts, available: false}
	if _, err := PostVersionedECL(ctx, unavailable, app, result, companyID, journalID, "ecl_standard", "risk_officer"); !errors.Is(err, ErrECLPostingCapabilityUnavailable) {
		t.Fatalf("unavailable capability = %v, want ErrECLPostingCapabilityUnavailable", err)
	}
	if _, err := PostVersionedECL(ctx, cap, app, result, companyID, journalID, " ", "risk_officer"); !errors.Is(err, ErrECLJournalMappingUnavailable) {
		t.Fatalf("blank mapping = %v, want ErrECLJournalMappingUnavailable", err)
	}
	if _, err := PostVersionedECL(ctx, cap, nil, result, companyID, journalID, "ecl_standard", "risk_officer"); !errors.Is(err, ErrECLPostingCapabilityUnavailable) {
		t.Fatalf("nil app = %v, want ErrECLPostingCapabilityUnavailable", err)
	}
	if _, err := PostVersionedECL(ctx, r2RejectingPostingCap{}, app, result, companyID, journalID, "ecl_standard", "risk_officer"); err == nil {
		t.Fatal("expected account resolution error")
	}
	invalidResult := result
	invalidResult.InputFingerprint = "bad"
	if _, err := PostVersionedECL(ctx, cap, app, invalidResult, companyID, journalID, "ecl_standard", "risk_officer"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("invalid result = %v, want ErrInvalidVersionedInput", err)
	}
	if _, err := PostVersionedECL(ctx, cap, r2RejectingPostingApp{}, result, companyID, journalID, "ecl_standard", "risk_officer"); err == nil {
		t.Fatal("expected posting error")
	}
}

func TestR2ModulePostVersionedECLBuildError(t *testing.T) {
	module := &Module{}
	if err := module.Initialize(context.Background(), testModulePorts{
		entries: fakeEntryReader{}, masterData: fakeMasterDataReader{},
		application: fakeApplication{}, posting: &recordingPoster{},
	}); err != nil {
		t.Fatal(err)
	}
	invalidResult := VersionedECLResult{
		ModelVersion: "v1", InputFingerprint: "bad",
		CategoryChanges: []CategoryAllowanceChange{{Category: AmortisedCost, AllowanceChange: measurementMoney(t, "1")}},
	}
	accounts := ECLCategoryAccounts{
		AmortisedCost: ECLAccounts{ImpairmentLoss: uuid.New(), Allowance: uuid.New()},
	}
	if _, err := module.PostVersionedECL(context.Background(), invalidResult, accounts,
		uuid.New(), uuid.New(), "risk_officer", "key"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("invalid build = %v, want ErrInvalidVersionedInput", err)
	}
}

func TestR2BuildVersionedECLEntriesBranches(t *testing.T) {
	result, err := EvaluateVersionedECL(versionedGoldenInput(t))
	if err != nil {
		t.Fatal(err)
	}
	accounts := ECLCategoryAccounts{
		AmortisedCost: ECLAccounts{ImpairmentLoss: uuid.New(), Allowance: uuid.New()},
		FVOCI:         ECLAccounts{ImpairmentLoss: uuid.New(), OCIReserve: uuid.New()},
	}
	companyID, journalID := uuid.New(), uuid.New()

	zeroChange := result
	zeroChange.CategoryChanges = []CategoryAllowanceChange{{Category: AmortisedCost, AllowanceChange: measurementMoney(t, "0")}}
	if _, err := BuildVersionedECLEntries(zeroChange, accounts, companyID, journalID, "risk_officer"); !errors.Is(err, ErrECLZeroAdjustment) {
		t.Fatalf("zero change = %v, want ErrECLZeroAdjustment", err)
	}
	invalidCategory := result
	invalidCategory.CategoryChanges = []CategoryAllowanceChange{{Category: FVTPL, AllowanceChange: measurementMoney(t, "1")}}
	if _, err := BuildVersionedECLEntries(invalidCategory, accounts, companyID, journalID, "risk_officer"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("invalid category = %v, want ErrInvalidVersionedInput", err)
	}

	negativeChange := result
	negativeChange.CategoryChanges = []CategoryAllowanceChange{{Category: AmortisedCost, AllowanceChange: mustMoney(t, "-5", "USD")}}
	entries, err := BuildVersionedECLEntries(negativeChange, accounts, companyID, journalID, "risk_officer")
	if err != nil {
		t.Fatalf("negative change = %v", err)
	}
	assertBalancedLines(t, entries[0].Lines)
	assertLineDirection(t, entries[0].Lines[0], types.AccountID(accounts.AmortisedCost.Allowance), true, "5.00")

	invalidEntry := result
	invalidEntry.EvaluationDate = time.Time{}
	invalidEntry.CategoryChanges = []CategoryAllowanceChange{{Category: AmortisedCost, AllowanceChange: measurementMoney(t, "1")}}
	if _, err := BuildVersionedECLEntries(invalidEntry, accounts, companyID, journalID, "risk_officer"); !errors.Is(err, ErrInvalidVersionedInput) {
		t.Fatalf("invalid entry metadata = %v, want ErrInvalidVersionedInput", err)
	}

	invalidAccounts := accounts
	invalidAccounts.AmortisedCost.ImpairmentLoss = uuid.Nil
	if _, err := BuildVersionedECLEntries(result, invalidAccounts, companyID, journalID, "risk_officer"); !errors.Is(err, ErrECLInvalidAccounts) {
		t.Fatalf("missing impairment account = %v, want ErrECLInvalidAccounts", err)
	}
}
