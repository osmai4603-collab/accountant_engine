package ifrs16

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestEvaluateLeaseModificationDispatchesByHostDecision(t *testing.T) {
	contract := testContract(t)
	assessment := LeaseModificationAssessment{
		LeaseReference: contract.Reference, ModificationReference: "mod-2026-02",
		Decision: LeaseModificationNonSeparate, EffectiveDate: date(2026, 2, 1), AssessmentDate: date(2026, 1, 31),
		Source: "lease accounting review", EvidenceReference: "modification-review-2026-02",
		Rationale: "The changed consideration does not add a distinct right of use.",
	}
	rate := LeaseDiscountRateEvidence{
		Kind: LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.10"),
		Source: "treasury curve", Reference: "ibr-2026-02", SelectionRationale: "Host selected revised IBR.",
		AssessmentDate: date(2026, 1, 31), EffectiveFrom: date(2026, 2, 1), ValidUntil: date(2027, 1, 31),
	}
	result, err := EvaluateLeaseModification(LeaseModificationInput{
		Assessment: assessment, ExistingLease: contract,
		RemainingPayments:           []LeasePayment{{DueDate: date(2026, 3, 1), Amount: money(t, "105", "USD")}},
		RevisedDiscountRateEvidence: &rate,
		LiabilityCarryingAmount:     money(t, "100", "USD"), ROUCarryingAmount: money(t, "80", "USD"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.NonSeparateRemeasurement == nil || result.SeparateLease != nil ||
		result.NonSeparateRemeasurement.ModificationReference != "mod-2026-02" ||
		result.NonSeparateRemeasurement.AssessmentReference != "modification-review-2026-02" ||
		result.NonSeparateRemeasurement.RateEvidence.Reference != rate.Reference {
		t.Fatalf("non-separate remeasurement did not retain host assessment: %+v", result)
	}

	separateAssessment := assessment
	separateAssessment.Decision = LeaseModificationSeparate
	separateAssessment.ModificationReference = "mod-2026-04"
	separateAssessment.EffectiveDate = date(2026, 4, 1)
	separateAssessment.AssessmentDate = date(2026, 3, 31)
	separateTerms := &SeparateLeaseTerms{
		Reference:          "test-lease/mod-2026-04",
		Payments:           []LeasePayment{{DueDate: date(2027, 4, 1), Amount: money(t, "110", "USD")}},
		InitialDirectCosts: money(t, "0", "USD"),
		Prepayments:        money(t, "0", "USD"),
		LeaseIncentives:    money(t, "0", "USD"),
		InitialMeasurement: LeaseInitialMeasurementEvidence{
			DiscountRate: LeaseDiscountRateEvidence{
				Kind: LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.10"),
				Source: "treasury curve", Reference: "ibr-2026-04", SelectionRationale: "Host selected IBR.",
				AssessmentDate: date(2026, 3, 31), EffectiveFrom: date(2026, 4, 1), ValidUntil: date(2027, 3, 31),
			},
		},
	}
	separate, err := EvaluateLeaseModification(LeaseModificationInput{
		Assessment: separateAssessment, ExistingLease: contract, SeparateLease: separateTerms,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !separate.ExistingLeaseUnchanged || separate.SeparateLease == nil ||
		separate.SeparateLease.Reference != separateTerms.Reference || separate.NonSeparateRemeasurement != nil {
		t.Fatalf("separate modification should create a new lease only: %+v", separate)
	}
}

func TestEvaluateLeaseModificationRejectsMissingOrInconsistentEvidence(t *testing.T) {
	contract := testContract(t)
	base := LeaseModificationAssessment{
		LeaseReference: contract.Reference, ModificationReference: "mod-1",
		Decision: LeaseModificationNonSeparate, EffectiveDate: date(2026, 2, 1), AssessmentDate: date(2026, 1, 31),
		Source: "host review", EvidenceReference: "review-1", Rationale: "non-separate",
	}
	if _, err := EvaluateLeaseModification(LeaseModificationInput{Assessment: base, ExistingLease: contract}); !errors.Is(err, ErrInvalidModificationEvidence) {
		t.Fatalf("missing remeasurement evidence error = %v", err)
	}
	base.Decision = "unknown"
	if _, err := EvaluateLeaseModification(LeaseModificationInput{Assessment: base, ExistingLease: contract}); !errors.Is(err, ErrInvalidModificationEvidence) {
		t.Fatalf("unsupported decision error = %v", err)
	}
	base.Decision = LeaseModificationSeparate
	if _, err := EvaluateLeaseModification(LeaseModificationInput{Assessment: base, ExistingLease: contract}); !errors.Is(err, ErrInvalidModificationEvidence) {
		t.Fatalf("missing separate terms error = %v", err)
	}
}

func TestNonSeparateScopeReductionDerecognizesROUProportionally(t *testing.T) {
	contract := testContract(t)
	assessment := LeaseModificationAssessment{
		LeaseReference: contract.Reference, ModificationReference: "scope-reduction-2026-02",
		Decision: LeaseModificationNonSeparate, EffectiveDate: date(2026, 2, 1), AssessmentDate: date(2026, 1, 31),
		Source: "lease accounting review", EvidenceReference: "space-reduction-42",
		Rationale: "Host concluded that 25% of the leased floor area was terminated.",
	}
	rate := LeaseDiscountRateEvidence{
		Kind: LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.10"),
		Source: "treasury curve", Reference: "ibr-2026-02", SelectionRationale: "Revised rate at modification.",
		AssessmentDate: date(2026, 1, 31), EffectiveFrom: date(2026, 2, 1), ValidUntil: date(2027, 1, 31),
	}
	evaluation, err := EvaluateLeaseModification(LeaseModificationInput{
		Assessment: assessment, ExistingLease: contract,
		RemainingPayments:           []LeasePayment{{DueDate: date(2026, 3, 1), Amount: money(t, "75", "USD")}},
		RevisedDiscountRateEvidence: &rate,
		LiabilityCarryingAmount:     money(t, "100", "USD"), ROUCarryingAmount: money(t, "80", "USD"),
		ScopeReductionProportion: decimal.RequireFromString("0.25"),
	})
	if err != nil {
		t.Fatal(err)
	}
	result := evaluation.NonSeparateRemeasurement
	if result == nil || !result.ROUDerecognized.Equal(money(t, "20", "USD")) ||
		!result.TerminationGainLoss.Equal(money(t, "5", "USD")) ||
		!result.ModificationGain.Equal(money(t, "5", "USD")) || !result.ModificationLoss.Amount().IsZero() ||
		!result.ScopeReductionProportion.Equal(decimal.RequireFromString("0.25")) {
		t.Fatalf("scope reduction allocation = %+v", result)
	}
	entry, err := BuildModificationEntry(*result, testAccounts(), uuid.New(), uuid.New(), "tester")
	if err != nil {
		t.Fatal(err)
	}
	assertBalanced(t, entry)
	if !strings.Contains(entry.Description, "scope-reduction-2026-02") {
		t.Fatalf("modification posting identity omitted reference: %q", entry.Description)
	}

	input := LeaseModificationInput{
		Assessment: assessment, ExistingLease: contract,
		RemainingPayments:           []LeasePayment{{DueDate: date(2026, 3, 1), Amount: money(t, "75", "USD")}},
		RevisedDiscountRateEvidence: &rate,
		LiabilityCarryingAmount:     money(t, "100", "USD"), ROUCarryingAmount: money(t, "80", "USD"),
		ScopeReductionProportion: decimal.NewFromInt(1),
	}
	if _, err := EvaluateLeaseModification(input); !errors.Is(err, ErrInvalidModificationEvidence) {
		t.Fatalf("full termination must use the termination workflow, error = %v", err)
	}
}
