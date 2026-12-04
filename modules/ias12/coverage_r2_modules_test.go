package ias12

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func r2TaxBalance(id string) TaxBalance {
	return TaxBalance{
		ID: id, Kind: Asset,
		CarryingAmount:       mustIAS12Money("100", "USD"),
		TaxBase:              mustIAS12Money("80", "USD"),
		Rate:                 testRate("0.25"),
		CarryingAmountSource: "r2-carry-src",
		TaxBaseSource:        "r2-tax-base-src",
		ExpectedReversalDate: time.Date(2027, 9, 30, 0, 0, 0, 0, time.UTC),
	}
}

func r2ReconciliationInput(t *testing.T) TaxReconciliationInput {
	t.Helper()
	return TaxReconciliationInput{
		Period:                    testPeriod(Annual),
		AccountingProfitBeforeTax: testMoney(t, "1000", "USD"),
		StatutoryRate:             testRate("0.25"),
		CurrentTaxExpense:         testMoney(t, "200", "USD"),
		DeferredTaxExpense:        testMoney(t, "50", "USD"),
	}
}

func TestR2IAS12MeasureErrorBranches(t *testing.T) {
	period := testPeriod(Annual)
	tests := []struct {
		name    string
		mutate  func(*TaxBalance)
		wantErr error
	}{
		{name: "blank id", mutate: func(b *TaxBalance) { b.ID = " " }, wantErr: ErrInvalidInput},
		{name: "invalid kind", mutate: func(b *TaxBalance) { b.Kind = BalanceKind("other") }, wantErr: ErrInvalidInput},
		{name: "negative carrying", mutate: func(b *TaxBalance) {
			b.CarryingAmount, _ = types.NewMoney(decimal.NewFromInt(-1), "USD")
		}, wantErr: types.ErrNegativeAmountProhibited},
		{name: "negative tax base", mutate: func(b *TaxBalance) {
			b.TaxBase, _ = types.NewMoney(decimal.NewFromInt(-1), "USD")
		}, wantErr: types.ErrNegativeAmountProhibited},
		{name: "mixed currency", mutate: func(b *TaxBalance) { b.TaxBase = mustIAS12Money("80", "EUR") }, wantErr: ErrCurrencyMismatch},
		{name: "negative rate", mutate: func(b *TaxBalance) { b.Rate.Value = decimal.NewFromInt(-1) }, wantErr: ErrInvalidRate},
		{name: "rate above one", mutate: func(b *TaxBalance) { b.Rate.Value = decimal.NewFromInt(2) }, wantErr: ErrInvalidRate},
		{name: "unenacted rate", mutate: func(b *TaxBalance) { b.Rate.Enacted = false }, wantErr: ErrRateNotEnacted},
		{name: "future rate", mutate: func(b *TaxBalance) { b.Rate.EnactedOn = period.AsOf.AddDate(0, 0, 1) }, wantErr: ErrRateNotEnacted},
		{name: "negative evidence amount", mutate: func(b *TaxBalance) {
			b.RecognitionEvidence = &DTARecognitionEvidence{
				Reference: "r2-evidence", Probable: true,
				SupportedDeductibleAmount: mustIAS12Money("-1", "USD"),
			}
		}, wantErr: types.ErrNegativeAmountProhibited},
		{name: "evidence currency mismatch", mutate: func(b *TaxBalance) {
			b.RecognitionEvidence = &DTARecognitionEvidence{
				Reference: "r2-evidence", Probable: true,
				SupportedDeductibleAmount: mustIAS12Money("10", "EUR"),
			}
		}, wantErr: ErrCurrencyMismatch},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			balance := r2TaxBalance("r2-1")
			test.mutate(&balance)
			if _, err := Measure([]TaxBalance{balance}, period); !errors.Is(err, test.wantErr) {
				t.Fatalf("Measure error = %v, want %v", err, test.wantErr)
			}
		})
	}

	duplicate := r2TaxBalance("r2-1")
	if _, err := Measure([]TaxBalance{r2TaxBalance("r2-1"), duplicate}, period); !errors.Is(err, ErrInvalidInput) ||
		!strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate balance = %v, want duplicate ErrInvalidInput", err)
	}
}

func mustIAS12Money(value, currency string) types.Money {
	money, err := types.NewMoneyFromString(value, currency)
	if err != nil {
		panic(err)
	}
	return money
}

func TestR2IAS12ReconcileErrorBranches(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*TaxReconciliationInput)
		wantErr error
	}{
		{name: "invalid period", mutate: func(in *TaxReconciliationInput) { in.Period.Kind = "invalid" }, wantErr: ErrInvalidMeasurementPeriod},
		{name: "zero-date period", mutate: func(in *TaxReconciliationInput) { in.Period.AsOf = time.Time{} }, wantErr: ErrInvalidMeasurementPeriod},
		{name: "blank profit", mutate: func(in *TaxReconciliationInput) { in.AccountingProfitBeforeTax = types.Money{} }, wantErr: ErrInvalidInput},
		{name: "invalid current tax", mutate: func(in *TaxReconciliationInput) {
			in.CurrentTaxExpense = types.Money{}
		}, wantErr: ErrInvalidInput},
		{name: "invalid deferred tax", mutate: func(in *TaxReconciliationInput) {
			in.DeferredTaxExpense = types.Money{}
		}, wantErr: ErrInvalidInput},
		{name: "current tax currency mismatch", mutate: func(in *TaxReconciliationInput) {
			in.CurrentTaxExpense = mustIAS12Money("200", "EUR")
		}, wantErr: ErrCurrencyMismatch},
		{name: "deferred tax currency mismatch", mutate: func(in *TaxReconciliationInput) {
			in.DeferredTaxExpense = mustIAS12Money("50", "EUR")
		}, wantErr: ErrCurrencyMismatch},
		{name: "negative statutory rate", mutate: func(in *TaxReconciliationInput) {
			in.StatutoryRate.Value = decimal.NewFromInt(-1)
		}, wantErr: ErrInvalidRate},
		{name: "unenacted statutory rate", mutate: func(in *TaxReconciliationInput) {
			in.StatutoryRate.Enacted = false
		}, wantErr: ErrRateNotEnacted},
		{name: "blank permanent difference", mutate: func(in *TaxReconciliationInput) {
			in.PermanentDifferences = []PermanentDifference{{Description: " ", Amount: mustIAS12Money("10", "USD")}}
		}, wantErr: ErrInvalidInput},
		{name: "invalid permanent difference amount", mutate: func(in *TaxReconciliationInput) {
			in.PermanentDifferences = []PermanentDifference{{Description: "r2-diff", Amount: types.Money{}}}
		}, wantErr: ErrInvalidInput},
		{name: "permanent difference currency mismatch", mutate: func(in *TaxReconciliationInput) {
			in.PermanentDifferences = []PermanentDifference{{Description: "r2-diff", Amount: mustIAS12Money("10", "EUR")}}
		}, wantErr: ErrCurrencyMismatch},
		{name: "invalid uncertain treatment", mutate: func(in *TaxReconciliationInput) {
			in.UncertainTaxTreatments = []UncertainTaxMeasurement{{TreatmentID: ""}}
		}, wantErr: ErrInvalidUncertainTaxTreatment},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := r2ReconciliationInput(t)
			test.mutate(&input)
			if _, err := Reconcile(input); !errors.Is(err, test.wantErr) {
				t.Fatalf("Reconcile error = %v, want %v", err, test.wantErr)
			}
		})
	}

	input := r2ReconciliationInput(t)
	base := UncertainTaxMeasurement{
		TreatmentID:                    "r2-treatment",
		Description:                    "r2 uncertain tax position",
		UnitOfAccount:                  IndividualTaxUnit,
		UnitOfAccountReference:         "r2-unit-of-account",
		AcceptanceProbable:             true,
		ReportedTaxAmount:              testMoney(t, "10", "USD"),
		RecognizedTaxAmount:            testMoney(t, "10", "USD"),
		UncertaintyAdjustment:          testMoney(t, "0", "USD"),
		LiabilityIncrease:              testMoney(t, "0", "USD"),
		LiabilityDecrease:              testMoney(t, "0", "USD"),
		TaxAssetIncrease:               testMoney(t, "0", "USD"),
		TaxAssetDecrease:               testMoney(t, "0", "USD"),
		AssessmentDate:                 time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
		AssessmentReference:            "r2-assessment",
		FactsAndCircumstancesReference: "r2-facts",
		LimitationDate:                 time.Date(2030, 9, 30, 0, 0, 0, 0, time.UTC),
	}
	input.UncertainTaxTreatments = []UncertainTaxMeasurement{base, base}
	if _, err := Reconcile(input); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate uncertain treatment = %v, want duplicate ErrInvalidInput", err)
	}

	input = r2ReconciliationInput(t)
	input.UncertainTaxTreatments = []UncertainTaxMeasurement{base}
	report, err := Reconcile(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.UncertainTaxTreatments) != 1 {
		t.Fatalf("uncertain treatments = %d, want 1", len(report.UncertainTaxTreatments))
	}
}

func TestR2IAS12EntityBranchCoverage(t *testing.T) {
	period := testPeriod(Annual)
	balance := r2TaxBalance("r2-entity")
	balance.Kind = Liability
	balance.CarryingAmount = mustIAS12Money("80", "USD")
	balance.TaxBase = mustIAS12Money("100", "USD")
	probable := true
	balance.FutureTaxableProfitProbable = &probable
	measurement, err := Measure([]TaxBalance{balance}, period)
	if err != nil {
		t.Fatal(err)
	}
	if len(measurement.Balances) != 1 || !measurement.Balances[0].DTL.Amount().Equal(decimal.RequireFromString("5")) {
		t.Fatalf("liability DTL = %+v", measurement.Balances)
	}

	asset := r2TaxBalance("r2-asset")
	asset.CarryingAmount = mustIAS12Money("80", "USD")
	asset.TaxBase = mustIAS12Money("100", "USD")
	asset.FutureTaxableProfitProbable = &probable
	measured, err := Measure([]TaxBalance{asset}, period)
	if err != nil {
		t.Fatal(err)
	}
	if !measured.Balances[0].DTA.Amount().Equal(decimal.RequireFromString("5")) {
		t.Fatalf("asset DTA = %+v", measured.Balances[0])
	}

	notProbable := false
	asset.FutureTaxableProfitProbable = &notProbable
	measured, err = Measure([]TaxBalance{asset}, period)
	if err != nil {
		t.Fatal(err)
	}
	if !measured.Balances[0].DTA.Amount().IsZero() {
		t.Fatalf("DTA with no probable profit = %+v", measured.Balances[0])
	}

	probability := true
	asset.FutureTaxableProfitProbable = &probability
	asset.RecognitionEvidence = &DTARecognitionEvidence{
		Reference: "r2-evidence", Probable: true,
		SupportedDeductibleAmount: mustIAS12Money("5", "USD"),
	}
	measured, err = Measure([]TaxBalance{asset}, period)
	if err != nil {
		t.Fatal(err)
	}
	if !measured.Balances[0].DTA.Amount().Equal(decimal.RequireFromString("1.25")) {
		t.Fatalf("bounded DTA = %+v", measured.Balances[0])
	}
}
