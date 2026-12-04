package ifrs9

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func r2MeasurementInput(t *testing.T, category MeasurementCategory, stage Stage) MeasurementInput {
	t.Helper()
	return MeasurementInput{
		InstrumentID:          uuid.New(),
		AsOf:                  testAsOf(),
		Classification:        validHostClassification(category),
		Stage:                 stage,
		OpeningGrossCarrying:  measurementMoney(t, "100"),
		ExistingLossAllowance: measurementMoney(t, "0"),
		PrincipalRepayments:   measurementMoney(t, "0"),
		EffectiveInterestRate: decimal.Zero,
		Period:                365 * 24 * time.Hour,
	}
}

func TestR2MeasureSubsequentPeriodRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*MeasurementInput)
		wantErr error
	}{
		{name: "missing instrument", mutate: func(in *MeasurementInput) { in.InstrumentID = uuid.Nil }},
		{name: "missing date", mutate: func(in *MeasurementInput) { in.AsOf = time.Time{} }},
		{name: "missing period", mutate: func(in *MeasurementInput) { in.Period = 0 }},
		{name: "unknown stage", mutate: func(in *MeasurementInput) { in.Stage = Stage("unknown") }},
		{name: "missing host assessment", mutate: func(in *MeasurementInput) {
			in.Classification.BusinessModelReference = " "
		}},
		{name: "effective rate at lower bound", mutate: func(in *MeasurementInput) {
			in.EffectiveInterestRate = decimal.NewFromInt(-1)
		}},
		{name: "allowance currency mismatch", mutate: func(in *MeasurementInput) {
			in.ExistingLossAllowance = mustMoney(t, "0", "EUR")
		}},
		{name: "principal currency mismatch", mutate: func(in *MeasurementInput) {
			in.PrincipalRepayments = mustMoney(t, "0", "EUR")
		}},
		{name: "negative gross", mutate: func(in *MeasurementInput) {
			in.OpeningGrossCarrying, _ = types.NewMoneyFromString("-1", "USD")
		}},
		{name: "negative allowance", mutate: func(in *MeasurementInput) {
			in.ExistingLossAllowance, _ = types.NewMoneyFromString("-1", "USD")
		}},
		{name: "negative principal", mutate: func(in *MeasurementInput) {
			in.PrincipalRepayments, _ = types.NewMoneyFromString("-1", "USD")
		}},
		{name: "allowance above gross", mutate: func(in *MeasurementInput) {
			in.ExistingLossAllowance = measurementMoney(t, "101")
		}},
		{name: "principal above gross", mutate: func(in *MeasurementInput) {
			in.PrincipalRepayments = measurementMoney(t, "101")
		}},
		{name: "amortised cost with carrying amount", mutate: func(in *MeasurementInput) {
			in.OpeningCarryingAmount = measurementMoney(t, "100")
		}},
		{name: "FVOCI with wrong carrying currency", mutate: func(in *MeasurementInput) {
			in.Classification = validHostClassification(FVOCI)
			in.OpeningCarryingAmount = mustMoney(t, "100", "EUR")
			in.FairValue = mustMoney(t, "100", "EUR")
		}},
		{name: "FVOCI with negative fair value", mutate: func(in *MeasurementInput) {
			in.Classification = validHostClassification(FVOCI)
			in.OpeningCarryingAmount = measurementMoney(t, "100")
			in.FairValue, _ = types.NewMoneyFromString("-1", "USD")
		}},
		{name: "negative amortised cost", mutate: func(in *MeasurementInput) {
			in.EffectiveInterestRate = decimal.RequireFromString("-0.5")
			in.PrincipalRepayments = measurementMoney(t, "100")
		}},
		{name: "negative amortised cost after interest", mutate: func(in *MeasurementInput) {
			in.EffectiveInterestRate = decimal.RequireFromString("-0.9")
			in.PrincipalRepayments = measurementMoney(t, "100")
		}},
		{name: "negative stage three closing carrying", mutate: func(in *MeasurementInput) {
			in.Stage = Stage3
			in.ExistingLossAllowance = measurementMoney(t, "50")
			in.PrincipalRepayments = measurementMoney(t, "100")
		}},
		{name: "interest overflows money precision", mutate: func(in *MeasurementInput) {
			in.EffectiveInterestRate = decimal.RequireFromString("1e27")
		}, wantErr: types.ErrAmountExceedsPrecision},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := r2MeasurementInput(t, AmortisedCost, Stage1)
			test.mutate(&input)
			want := test.wantErr
			if want == nil {
				want = ErrInvalidMeasurement
			}
			if _, err := MeasureSubsequentPeriod(input); !errors.Is(err, want) {
				t.Fatalf("MeasureSubsequentPeriod error = %v, want %v", err, want)
			}
		})
	}
}

func r2MeasurementResult(t *testing.T) MeasurementResult {
	t.Helper()
	input := r2MeasurementInput(t, AmortisedCost, Stage1)
	input.OpeningGrossCarrying = measurementMoney(t, "1000")
	input.PrincipalRepayments = measurementMoney(t, "100")
	input.EffectiveInterestRate = decimal.RequireFromString("0.1")
	result, err := MeasureSubsequentPeriod(input)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestR2BuildMeasurementEntryErrorBranches(t *testing.T) {
	result := r2MeasurementResult(t)
	accounts := MeasurementAccounts{Asset: uuid.New(), Cash: uuid.New(), InterestIncome: uuid.New()}
	companyID, journalID := uuid.New(), uuid.New()

	invalid := result
	invalid.InstrumentID = uuid.Nil
	if _, err := BuildMeasurementEntry(invalid, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("missing instrument = %v, want ErrInvalidMeasurement", err)
	}
	if _, err := BuildMeasurementEntry(result, accounts, uuid.Nil, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("missing company = %v, want ErrInvalidMeasurement", err)
	}
	if _, err := BuildMeasurementEntry(result, accounts, companyID, uuid.Nil, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("missing journal = %v, want ErrInvalidMeasurement", err)
	}
	invalid = result
	invalid.InputFingerprint = "short"
	if _, err := BuildMeasurementEntry(invalid, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("invalid fingerprint = %v, want ErrInvalidMeasurement", err)
	}
	invalid = result
	invalid.Category = FVOCI
	if _, err := BuildMeasurementEntry(invalid, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("category mismatch = %v, want ErrInvalidMeasurement", err)
	}
	acWithFairValue := result
	acWithFairValue.FairValueAdjustment = measurementMoney(t, "1")
	if _, err := BuildMeasurementEntry(acWithFairValue, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("amortised-cost fair-value movement = %v, want ErrInvalidMeasurement", err)
	}

	conflictingAccounts := accounts
	conflictingAccounts.InterestIncome = accounts.Asset
	if _, err := BuildMeasurementEntry(result, conflictingAccounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrMeasurementAccounts) {
		t.Fatalf("conflicting account roles = %v, want ErrMeasurementAccounts", err)
	}

	wrongCurrency := result
	wrongCurrency.PrincipalRepayments = mustMoney(t, "100", "EUR")
	if _, err := BuildMeasurementEntry(wrongCurrency, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrInvalidMeasurement) {
		t.Fatalf("currency mismatch in movement = %v, want ErrInvalidMeasurement", err)
	}

	subMinorUnit := result
	subMinorUnit.PrincipalRepayments, _ = types.NewMoney(decimal.Zero, "USD")
	subMinorUnit.InterestIncome, _ = types.NewMoney(decimal.RequireFromString("0.001"), "USD")
	if _, err := BuildMeasurementEntry(subMinorUnit, accounts, companyID, journalID, "reviewer"); !errors.Is(err, ErrMeasurementNoEntry) {
		t.Fatalf("sub-minor-unit movement = %v, want ErrMeasurementNoEntry", err)
	}
	if _, err := MeasurementIdempotencyPayloadHash(invalid, accounts, companyID, journalID); err == nil {
		t.Fatal("expected error from MeasurementIdempotencyPayloadHash")
	}

	recovery := result
	recovery.PrincipalRepayments, _ = types.NewMoney(decimal.NewFromInt(-100), "USD")
	entry, err := BuildMeasurementEntry(recovery, accounts, companyID, journalID, "reviewer")
	if err != nil {
		t.Fatalf("negative principal movement = %v", err)
	}
	assertBalancedLines(t, entry.Lines)
	assertLineDirection(t, entry.Lines[0], types.AccountID(accounts.Asset), true, "100.00")
}
