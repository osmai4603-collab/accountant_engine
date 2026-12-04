package ias12

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

func TestIAS12EnterpriseCapabilities(t *testing.T) {
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	ct, err := CalculateCurrentTaxFull(CurrentTaxFullInput{
		CompanyID:               uuid.New(),
		PeriodEnd:               now,
		AccountingProfit:        decimal.NewFromInt(1000),
		PermanentAdditions:      decimal.NewFromInt(100),
		PermanentDeductions:     decimal.NewFromInt(50),
		TemporaryNetAdjustment:  decimal.NewFromInt(50),
		TaxLossCarryforwardUsed: decimal.NewFromInt(100),
		StatutoryRate:           decimal.RequireFromString("0.20"),
		TaxCreditsApplied:       decimal.NewFromInt(20),
		Currency:                "USD",
		Jurisdiction:            "US-FED",
		TaxLawSourceReference:   "IRC §11", TaxableProfitSourceRef: "tax-return-workpaper-2026",
		AdjustmentsSourceRef: "tax-adjustment-schedule-2026", LossCarryforwardSourceRef: "loss-rollforward-2026",
		TaxCreditsSourceRef: "credit-register-2026", RateEnactedOn: time.Date(2025, 7, 4, 0, 0, 0, 0, time.UTC),
		RateEffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), RateSourceReference: "tax-law-rate-table-2026",
	})
	if err != nil || !ct.TaxableProfit.Equal(decimal.NewFromInt(1000)) || !ct.NetCurrentTax.Equal(decimal.NewFromInt(180)) {
		t.Fatalf("current tax = %+v, %v", ct, err)
	}
	if !ct.TaxCreditsUsed.Equal(decimal.NewFromInt(20)) || !ct.TaxCreditsUnused.IsZero() ||
		ct.TaxLawSourceReference != "IRC §11" || ct.RateSourceReference != "tax-law-rate-table-2026" {
		t.Fatalf("current tax did not retain applied credits and tax provenance: %+v", ct)
	}

	pres, err := BuildTaxPresentationAndDisclosure(TaxPresentationInput{
		CompanyID:                     types.NewCompanyID(),
		PeriodStart:                   now.AddDate(0, -11, -30),
		PeriodEnd:                     now,
		CurrentTaxAssets:              decimal.NewFromInt(50),
		CurrentTaxLiabilities:         decimal.NewFromInt(200),
		DeferredTaxAssets:             decimal.NewFromInt(300),
		DeferredTaxLiabilities:        decimal.NewFromInt(100),
		LegallyEnforceableRight:       true,
		CurrentTaxExpense:             decimal.NewFromInt(180),
		DeferredTaxExpense:            decimal.NewFromInt(-20),
		Currency:                      "USD",
		CurrentBalanceSourceReference: "current-tax-ledger-2026", DeferredBalanceSourceReference: "deferred-tax-register-2026",
		ExpenseSourceReference: "tax-expense-workpaper-2026", OffsetRightEvidenceReference: "offset-memo-2026",
	})
	if err != nil || !pres.NetCurrentTaxLiability.Equal(decimal.NewFromInt(150)) || !pres.NetDeferredTaxAsset.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("presentation = %+v, %v", pres, err)
	}
	missingRightEvidence := TaxPresentationInput{
		CompanyID: types.NewCompanyID(), PeriodStart: now.AddDate(-1, 0, 1), PeriodEnd: now,
		CurrentTaxAssets: decimal.NewFromInt(1), CurrentTaxLiabilities: decimal.NewFromInt(2),
		DeferredTaxAssets: decimal.NewFromInt(1), DeferredTaxLiabilities: decimal.NewFromInt(2),
		LegallyEnforceableRight: true, Currency: "USD",
		CurrentBalanceSourceReference: "current", DeferredBalanceSourceReference: "deferred", ExpenseSourceReference: "expense",
	}
	if _, err := BuildTaxPresentationAndDisclosure(missingRightEvidence); err == nil {
		t.Fatal("offsetting without a supporting legal-right reference was accepted")
	}

	missingTaxLaw := CurrentTaxFullInput{
		CompanyID: uuid.New(), PeriodEnd: now, Currency: "USD", Jurisdiction: "US-FED",
		TaxableProfitSourceRef: "profit", AdjustmentsSourceRef: "adjustments",
		RateEnactedOn: now.AddDate(0, -1, 0), RateEffectiveFrom: now.AddDate(0, -1, 0), RateSourceReference: "rate",
	}
	if _, err := CalculateCurrentTaxFull(missingTaxLaw); err == nil {
		t.Fatal("current-tax assessment without tax-law source was accepted")
	}

	mod := NewModule(nil)
	mod.SetProfileConfig(standards.StandardProfileConfig{
		Edition:       "IAS 12 (2024)",
		Amendments:    []string{"International Tax Reform - Pillar Two Model Rules"},
		EffectiveDate: "2026-01-01",
		Jurisdiction:  "EU-IFRS",
	})
	desc := mod.Descriptor()
	if err := desc.Profile.Validate(); err != nil {
		t.Fatalf("profile validate: %v", err)
	}
}
