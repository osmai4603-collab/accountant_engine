package ifrs16

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/reporting"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

func saleAndLeasebackEvidence() SaleAndLeasebackAssessmentEvidence {
	return SaleAndLeasebackAssessmentEvidence{
		TransferAssessmentSource: "IFRS 15 control review", TransferAssessmentReference: "control-review-2026-06",
		TransferAssessmentDate:    time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC),
		TransferDecisionRationale: "The host concluded control transferred to the buyer-lessor.",
		FairValueSource:           "independent valuation", FairValueReference: "valuation-2026-06",
		FairValueAssessmentDate: time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC),
		MarketLeasePVSource:     "market rental valuation", MarketLeasePVReference: "market-rent-pv-2026-06",
		MarketLeasePVAssessmentDate:  time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC),
		OffMarketAssessmentReference: "off-market-review-2026-06",
	}
}

func TestIFRS16EnterpriseCapabilities(t *testing.T) {
	now := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)

	slb, err := EvaluateSaleAndLeaseback(SaleAndLeasebackInput{
		ContractID:          uuid.New(),
		AssetCarryingAmount: decimal.NewFromInt(800),
		AssetFairValue:      decimal.NewFromInt(1000),
		SaleProceeds:        decimal.NewFromInt(1000),
		LeaseLiabilityPV:    decimal.NewFromInt(400),
		TransferSatisfied:   true,
		Currency:            "USD",
		EffectiveDate:       now,
	})
	if err != nil || !slb.ROUAsset.Equal(decimal.RequireFromString("320")) || !slb.GainLossRecognized.Equal(decimal.RequireFromString("120")) {
		t.Fatalf("sale and leaseback = %+v, %v", slb, err)
	}

	sub, err := ClassifyAndMeasureSublease(SubleaseInput{
		SubleaseID:           uuid.New(),
		HeadLeaseROUCarrying: decimal.NewFromInt(300),
		SubleaseReceiptsPV:   decimal.NewFromInt(350),
		Classification:       SubleaseFinance,
		Currency:             "USD",
	})
	if err != nil || !sub.GainLossOnSublease.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("sublease = %+v, %v", sub, err)
	}

	vp, err := RemeasureVariablePayments(VariablePaymentInput{
		LeaseID:             uuid.New(),
		BasePayment:         decimal.NewFromInt(1000),
		LinkedToIndexOrRate: true,
		InitialIndex:        decimal.NewFromInt(100),
		CurrentIndex:        decimal.NewFromInt(110),
		Currency:            "USD",
	})
	if err != nil || !vp.LeaseLiabilityIncluded.Equal(decimal.NewFromInt(1100)) {
		t.Fatalf("variable payment = %+v, %v", vp, err)
	}

	newLiab, newROU, delta := ReassessIndexOrRate(decimal.NewFromInt(1000), decimal.NewFromInt(1150), decimal.NewFromInt(900))
	if !newLiab.Equal(decimal.NewFromInt(1150)) || !newROU.Equal(decimal.NewFromInt(1050)) || !delta.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("reassess = %s, %s, %s", newLiab, newROU, delta)
	}

	impROU, impLoss := AssessROUImpairment(decimal.NewFromInt(1050), decimal.NewFromInt(900))
	if !impROU.Equal(decimal.NewFromInt(900)) || !impLoss.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("impairment = %s, %s", impROU, impLoss)
	}

	termGL := TerminateLease(decimal.NewFromInt(500), decimal.NewFromInt(450), decimal.NewFromInt(20))
	if !termGL.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("termination gain/loss = %s", termGL)
	}

	mod := &Module{}
	mod.SetProfileConfig(standards.StandardProfileConfig{
		Edition:       "IFRS 16 (2024)",
		Amendments:    []string{"Lease Liability in a Sale and Leaseback"},
		EffectiveDate: "2026-01-01",
		Jurisdiction:  "IASB",
	})
	desc := mod.Descriptor()
	if err := desc.Profile.Validate(); err != nil {
		t.Fatalf("profile validate: %v", err)
	}
	discs, err := mod.GetDisclosures(context.Background(), reporting.DisclosureQuery{CompanyID: types.NewCompanyID()})
	if err != nil || len(discs) != 0 {
		t.Fatalf("GetDisclosures = %+v, %v", discs, err)
	}
}

func TestSaleAndLeasebackEvidenceSeparatesLeaseLiabilityAndOffMarketTerms(t *testing.T) {
	effective := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	base := SaleAndLeasebackInput{
		ContractID: uuid.New(), AssetCarryingAmount: decimal.NewFromInt(800),
		AssetFairValue: decimal.NewFromInt(1000), SaleProceeds: decimal.NewFromInt(1100),
		LeaseLiabilityPV: decimal.NewFromInt(400), MarketLeasePaymentsPV: decimal.NewFromInt(400),
		OffMarketBasis: OffMarketSalePriceBasis, TransferSatisfied: true,
		Currency: "USD", EffectiveDate: effective,
	}
	result, err := EvaluateSaleAndLeasebackWithEvidence(base, saleAndLeasebackEvidence())
	if err != nil {
		t.Fatal(err)
	}
	if !result.ROUAsset.Equal(decimal.NewFromInt(320)) || !result.LeaseLiability.Equal(decimal.NewFromInt(400)) ||
		!result.GainLossRecognized.Equal(decimal.NewFromInt(120)) ||
		!result.AdditionalFinancing.Equal(decimal.NewFromInt(100)) || !result.LeasePrepayment.IsZero() ||
		!result.SaleProceedsAtFairValue.Equal(decimal.NewFromInt(1000)) || result.AssessmentEvidence == nil {
		t.Fatalf("above-market sale proceeds should be financing separate from the lease liability: %+v", result)
	}

	belowMarket := base
	belowMarket.SaleProceeds = decimal.NewFromInt(950)
	belowMarket.MarketLeasePaymentsPV = decimal.NewFromInt(400)
	result, err = EvaluateSaleAndLeasebackWithEvidence(belowMarket, saleAndLeasebackEvidence())
	if err != nil {
		t.Fatal(err)
	}
	if !result.ROUAsset.Equal(decimal.NewFromInt(370)) || !result.LeasePrepayment.Equal(decimal.NewFromInt(50)) ||
		!result.AdditionalFinancing.IsZero() || !result.SaleProceedsAtFairValue.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("below-market sale proceeds should be a lease prepayment: %+v", result)
	}

	marketBasis := base
	marketBasis.SaleProceeds = decimal.NewFromInt(1000)
	marketBasis.LeaseLiabilityPV = decimal.NewFromInt(430)
	marketBasis.MarketLeasePaymentsPV = decimal.NewFromInt(400)
	marketBasis.OffMarketBasis = OffMarketLeasePVBasis
	result, err = EvaluateSaleAndLeasebackWithEvidence(marketBasis, saleAndLeasebackEvidence())
	if err != nil || !result.AdditionalFinancing.Equal(decimal.NewFromInt(30)) ||
		!result.SaleProceedsAtFairValue.Equal(decimal.NewFromInt(970)) {
		t.Fatalf("contractual versus market lease PV basis = %+v, %v", result, err)
	}

	missingEvidence := saleAndLeasebackEvidence()
	missingEvidence.MarketLeasePVReference = " "
	if _, err := EvaluateSaleAndLeasebackWithEvidence(base, missingEvidence); err == nil {
		t.Fatal("missing market rent valuation reference should fail")
	}

	invalidRatio := base
	invalidRatio.MarketLeasePaymentsPV = decimal.NewFromInt(1100)
	if _, err := EvaluateSaleAndLeasebackWithEvidence(invalidRatio, saleAndLeasebackEvidence()); err == nil {
		t.Fatal("market lease PV above asset fair value should fail closed")
	}
}

func TestSubleaseEvidenceAllocatesDerecognizedROUProportion(t *testing.T) {
	effective := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	input := SubleaseInput{
		SubleaseID: uuid.New(), HeadLeaseROUCarrying: decimal.NewFromInt(300),
		SubleaseReceiptsPV: decimal.NewFromInt(200), ROUProportion: decimal.RequireFromString("0.4"),
		Classification: SubleaseFinance, Currency: "USD", EffectiveDate: effective,
	}
	evidence := SubleaseAssessmentEvidence{
		Source: "lease accounting review", Reference: "sublease-review-2026-06",
		AssessmentDate: effective.AddDate(0, 0, -1), Rationale: "Host concluded substantially all risks and rewards transfer.",
	}
	result, err := ClassifyAndMeasureSubleaseWithEvidence(input, evidence)
	if err != nil {
		t.Fatal(err)
	}
	if !result.ROUDerecognized.Equal(decimal.NewFromInt(120)) ||
		!result.NetInvestment.Equal(decimal.NewFromInt(200)) ||
		!result.GainLossOnSublease.Equal(decimal.NewFromInt(80)) ||
		result.AssessmentEvidence == nil || result.ROUProportion.String() != "0.4" {
		t.Fatalf("evidenced partial finance sublease = %+v", result)
	}

	input.ROUProportion = decimal.RequireFromString("1.2")
	if _, err := ClassifyAndMeasureSubleaseWithEvidence(input, evidence); err == nil {
		t.Fatal("ROU derecognition proportion over 100% should fail")
	}
	input.ROUProportion = decimal.RequireFromString("0.4")
	evidence.AssessmentDate = effective.AddDate(0, 0, 1)
	if _, err := ClassifyAndMeasureSubleaseWithEvidence(input, evidence); err == nil {
		t.Fatal("future sublease assessment should fail")
	}
}
