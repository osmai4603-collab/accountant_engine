package ifrs9

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

func TestIFRS9EnterpriseCapabilities(t *testing.T) {
	now := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)

	derec, err := EvaluateDerecognition(DerecognitionInput{
		EventID:                 uuid.New(),
		InstrumentID:            uuid.New(),
		Kind:                    DerecognitionTransfer,
		GrossCarryingAmount:     decimal.NewFromInt(1000),
		LossAllowance:           decimal.NewFromInt(50),
		ConsiderationReceived:   decimal.NewFromInt(980),
		Currency:                "USD",
		EffectiveDate:           now,
		TransferConclusion:      TransferFullDerecognition,
		AssessmentSource:        "settlement review",
		HostConclusionRationale: "All rights to the contractual cash flows were transferred.",
		HostEvidenceReference:   "TRANSFER-2026-01",
	})
	if err != nil || !derec.Derecognized || !derec.DerecognitionGainLoss.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("derecognition = %+v, %v", derec, err)
	}

	hedge, err := EvaluateHedgeEffectiveness(HedgeInput{
		RelationshipID: uuid.New(), HedgingInstrumentID: uuid.New(), HedgedItemID: uuid.New(),
		Type: HedgeCashFlow, HedgingInstrumentGain: decimal.NewFromInt(120),
		HedgedItemGain: decimal.NewFromInt(-100), Currency: "USD", EffectiveDate: now,
		DocumentationRef: "HEDGE-DOC-01", AssessmentSource: "treasury risk report",
		AssessmentReference: "HEDGE-ASSESMENT-01", RiskManagementObjective: "offset forecast interest cash flows",
		HedgeRatio: decimal.NewFromInt(1), EconomicRelationshipExists: true,
		CreditRiskNotDominant: true, PolicyPermitsDollarOffset: true,
	})
	if err != nil || !hedge.EffectivePortionOCI.Equal(decimal.NewFromInt(100)) || !hedge.IneffectivenessPL.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("hedge = %+v, %v", hedge, err)
	}
	fairValueHedgeInput := HedgeInput{
		RelationshipID: uuid.New(), HedgingInstrumentID: uuid.New(), HedgedItemID: uuid.New(),
		Type: HedgeFairValue, HedgingInstrumentGain: decimal.NewFromInt(50), HedgedItemGain: decimal.NewFromInt(-40),
		Currency: "USD", EffectiveDate: now, DocumentationRef: "FV-HEDGE-DOC",
		AssessmentSource: "treasury risk report", AssessmentReference: "FV-HEDGE-2026-Q2",
		RiskManagementObjective: "offset fixed-rate exposure", HedgeRatio: decimal.NewFromInt(1),
		EconomicRelationshipExists: true, CreditRiskNotDominant: true, PolicyPermitsDollarOffset: true,
	}
	fairValueHedge, err := EvaluateHedgeEffectiveness(fairValueHedgeInput)
	if err != nil || !fairValueHedge.FairValueAdjPL.Equal(decimal.NewFromInt(-40)) ||
		!fairValueHedge.IneffectivenessPL.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("fair-value hedge = %+v, err=%v", fairValueHedge, err)
	}
	badDesignation := fairValueHedgeInput
	badDesignation.CreditRiskNotDominant = false
	if _, err := EvaluateHedgeEffectiveness(badDesignation); !errors.Is(err, ErrHedgeDesignationInvalid) {
		t.Fatalf("hedge with dominant credit risk error = %v", err)
	}
	wrongOffset := fairValueHedgeInput
	wrongOffset.HedgedItemGain = decimal.NewFromInt(40)
	if _, err := EvaluateHedgeEffectiveness(wrongOffset); !errors.Is(err, ErrHedgeOffsetDirection) {
		t.Fatalf("same-direction hedge movement error = %v", err)
	}

	if err := ValidateModelGovernance(ModelGovernanceInput{
		ModelVersion: "v2.1", SPPIAssessmentRef: "SPPI-01", BusinessModelRef: "BM-01",
		IndependentReviewerID: "reviewer-1", ReviewerIsIndependent: true,
		ValidationReportRef:  "VAL-2026-01",
		ValidationReportHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ApprovalReference:    "risk-committee-approval-2026-07", Approved: true,
		ValidatedAt: now, ReviewExpiresAt: now.AddDate(1, 0, 0),
	}); err != nil {
		t.Fatalf("ValidateModelGovernance: %v", err)
	}
	governance := ModelGovernanceInput{
		ModelVersion: "v2.1", SPPIAssessmentRef: "SPPI-01", BusinessModelRef: "BM-01",
		IndependentReviewerID: "reviewer-1", ReviewerIsIndependent: true,
		ValidationReportRef:  "VAL-2026-01",
		ValidationReportHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ApprovalReference:    "risk-committee-approval-2026-07", Approved: true,
		ValidatedAt: now, ReviewExpiresAt: now.AddDate(1, 0, 0),
	}
	if err := ValidateModelGovernanceAt(governance, now.AddDate(0, 6, 0)); err != nil {
		t.Fatalf("current model validation rejected: %v", err)
	}
	if err := ValidateModelGovernanceAt(governance, now.AddDate(1, 0, 1)); err == nil {
		t.Fatal("expired model validation was accepted")
	}
	governance.ReviewerIsIndependent = false
	if err := ValidateModelGovernance(governance); err == nil {
		t.Fatal("non-independent model reviewer was accepted")
	}

	mod := &Module{}
	mod.SetProfileConfig(standards.StandardProfileConfig{
		Edition:       "IFRS 9 (2024)",
		Amendments:    []string{"Classification and Measurement Amendments 2024"},
		EffectiveDate: "2026-01-01",
		Jurisdiction:  "EU-IFRS",
	})
	desc := mod.Descriptor()
	if desc.Profile.Jurisdiction != "EU-IFRS" || desc.Profile.Edition != "IFRS 9 (2024)" {
		t.Fatalf("unexpected profile config: %+v", desc.Profile)
	}
	if err := desc.Profile.Validate(); err != nil {
		t.Fatalf("profile validate: %v", err)
	}
}
