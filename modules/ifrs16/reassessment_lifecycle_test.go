package ifrs16

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvaluateLeaseReassessmentSelectsDiscountRateByReason(t *testing.T) {
	contract := reassessmentContract(t)
	assessment := LeaseReassessmentAssessment{
		LeaseReference: contract.Reference, EventReference: "index-review-2026-07",
		Reason: LeaseReassessmentIndexOrRate, EffectiveDate: date(2026, 7, 1), AssessmentDate: date(2026, 6, 30),
		Source: "lease review", EvidenceReference: "cpi-review-2026-06", Rationale: "The contractual CPI adjustment took effect.",
	}
	payments := []LeasePayment{{DueDate: date(2027, 7, 1), Amount: money(t, "120", "USD")}}
	input := LeaseReassessmentInput{
		Assessment: assessment, Contract: contract, RemainingPayments: payments,
		LiabilityCarryingAmount: money(t, "100", "USD"), ROUCarryingAmount: money(t, "80", "USD"),
	}
	indexResult, err := EvaluateLeaseReassessment(input)
	if err != nil {
		t.Fatal(err)
	}
	expectedOriginal, err := PresentValue(payments, assessment.EffectiveDate, decimal.RequireFromString("0.10"), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if indexResult.RateBasis != LeaseReassessmentOriginalRate ||
		!indexResult.Measurement.RemeasuredLiability.Equal(expectedOriginal) ||
		indexResult.Measurement.ModificationReference != assessment.EventReference ||
		indexResult.Measurement.RateEvidence.Reference != contract.DiscountRateEvidence.Reference {
		t.Fatalf("index reassessment did not retain original rate and event evidence: %+v", indexResult)
	}
	entry, err := BuildReassessmentEntry(indexResult, testAccounts(), uuid.New(), uuid.New(), "tester")
	if err != nil {
		t.Fatal(err)
	}
	assertBalanced(t, entry)
	if !strings.HasPrefix(entry.Description, "reassessment:") || !strings.Contains(entry.Description, assessment.EventReference) {
		t.Fatalf("reassessment posting identity omitted event reference: %q", entry.Description)
	}

	assessment.Reason = LeaseReassessmentFloatingRate
	assessment.EventReference = "floating-rate-review-2026-07"
	revisedRate := LeaseDiscountRateEvidence{
		Kind: LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.20"),
		Source: "treasury curve", Reference: "ibr-2026-07", SelectionRationale: "Host updated its floating rate assessment.",
		AssessmentDate: date(2026, 6, 30), EffectiveFrom: date(2026, 7, 1), ValidUntil: date(2027, 6, 30),
	}
	input.Assessment = assessment
	input.RevisedDiscountRateEvidence = &revisedRate
	floatingResult, err := EvaluateLeaseReassessment(input)
	if err != nil {
		t.Fatal(err)
	}
	expectedRevised, err := PresentValue(payments, assessment.EffectiveDate, revisedRate.AnnualRate, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if floatingResult.RateBasis != LeaseReassessmentRevisedRate ||
		!floatingResult.Measurement.RemeasuredLiability.Equal(expectedRevised) ||
		floatingResult.Measurement.RateEvidence.Reference != revisedRate.Reference {
		t.Fatalf("floating-rate reassessment did not apply revised rate: %+v", floatingResult)
	}

	assessment.Reason = LeaseReassessmentLeaseTerm
	assessment.EventReference = "term-review-2026-07"
	input.Assessment = assessment
	termResult, err := EvaluateLeaseReassessment(input)
	if err != nil {
		t.Fatal(err)
	}
	if termResult.RateBasis != LeaseReassessmentRevisedRate || termResult.Measurement.DiscountRate.Cmp(revisedRate.AnnualRate) != 0 {
		t.Fatalf("lease-term reassessment did not apply revised rate: %+v", termResult)
	}
}

func TestEvaluateLeaseReassessmentRejectsMissingOrContradictoryEvidence(t *testing.T) {
	contract := reassessmentContract(t)
	base := LeaseReassessmentInput{
		Assessment: LeaseReassessmentAssessment{
			LeaseReference: contract.Reference, EventReference: "reassessment-1",
			Reason: LeaseReassessmentIndexOrRate, EffectiveDate: date(2026, 7, 1), AssessmentDate: date(2026, 6, 30),
			Source: "host review", EvidenceReference: "evidence-1", Rationale: "index change",
		},
		Contract: contract, RemainingPayments: []LeasePayment{{DueDate: date(2027, 7, 1), Amount: money(t, "120", "USD")}},
		LiabilityCarryingAmount: money(t, "100", "USD"), ROUCarryingAmount: money(t, "80", "USD"),
	}
	base.RevisedDiscountRateEvidence = contract.DiscountRateEvidence
	if _, err := EvaluateLeaseReassessment(base); !errors.Is(err, ErrInvalidReassessmentEvidence) {
		t.Fatalf("index reassessment with revised rate error = %v", err)
	}
	base.RevisedDiscountRateEvidence = nil
	base.Assessment.Reason = LeaseReassessmentLeaseTerm
	if _, err := EvaluateLeaseReassessment(base); !errors.Is(err, ErrInvalidReassessmentEvidence) {
		t.Fatalf("lease-term reassessment without revised rate error = %v", err)
	}
	base.Assessment.Reason = LeaseReassessmentIndexOrRate
	legacy := contract
	legacy.DiscountRateEvidence = nil
	base.Contract = legacy
	if _, err := EvaluateLeaseReassessment(base); !errors.Is(err, ErrInvalidReassessmentEvidence) {
		t.Fatalf("index reassessment without original rate evidence error = %v", err)
	}
	base.Contract = contract
	base.Assessment.AssessmentDate = date(2026, 7, 2)
	if _, err := EvaluateLeaseReassessment(base); !errors.Is(err, ErrInvalidReassessmentEvidence) {
		t.Fatalf("future assessment evidence error = %v", err)
	}
}

func reassessmentContract(t *testing.T) LeaseContract {
	t.Helper()
	contract, err := NewLeaseContractWithInitialMeasurementEvidence(
		date(2026, 1, 1), LeaseInitialMeasurementEvidence{DiscountRate: LeaseDiscountRateEvidence{
			Kind: LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.10"),
			Source: "treasury curve", Reference: "ibr-2026-01", SelectionRationale: "Host selected the incremental borrowing rate.",
			AssessmentDate: date(2025, 12, 31), EffectiveFrom: date(2026, 1, 1), ValidUntil: date(2027, 12, 31),
		}},
		[]LeasePayment{{DueDate: date(2027, 1, 1), Amount: money(t, "121", "USD")}},
		money(t, "0", "USD"), money(t, "0", "USD"), money(t, "0", "USD"), 1,
	)
	if err != nil {
		t.Fatal(err)
	}
	return contract.WithReference("reassessment-lease")
}
