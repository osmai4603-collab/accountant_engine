package ifrs16

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestLessorClassificationAndImplicitRateRequireHostEvidence(t *testing.T) {
	commencement := date(2026, 1, 1)
	operatingEvidence := LessorClassificationEvidence{
		Decision: LessorOperatingLease, Source: "lessor accounting review", Reference: "operating-classification-42",
		AssessmentDate: date(2025, 12, 31), Rationale: "The host concluded the lease is operating.",
	}
	operating, err := NewOperatingLeaseContractWithEvidence(
		commencement,
		[]LeasePayment{{DueDate: date(2026, 12, 31), Amount: money(t, "100", "USD")}},
		money(t, "200", "USD"), money(t, "0", "USD"), 1, operatingEvidence,
	)
	if err != nil || operating.ClassificationEvidence == nil ||
		operating.ClassificationEvidence.Reference != operatingEvidence.Reference {
		t.Fatalf("evidenced operating lease = %+v, %v", operating, err)
	}

	financeEvidence := LessorClassificationEvidence{
		Decision: LessorFinanceLease, Source: "lessor accounting review", Reference: "finance-classification-17",
		AssessmentDate: date(2025, 12, 31), Rationale: "The host concluded substantially all risks and rewards transfer.",
	}
	rateEvidence := LeaseDiscountRateEvidence{
		Kind: LeaseDiscountRateImplicit, AnnualRate: decimal.RequireFromString("0.10"),
		Source: "lease valuation model", Reference: "implicit-rate-calc-17",
		SelectionRationale: "Implicit rate can be readily determined from the contract.",
		AssessmentDate:     date(2025, 12, 31), EffectiveFrom: commencement, ValidUntil: date(2026, 12, 31),
	}
	finance, err := NewFinanceLeaseContractWithEvidence(
		commencement, rateEvidence,
		[]LeasePayment{{DueDate: date(2027, 1, 1), Amount: money(t, "110", "USD")}},
		money(t, "0", "USD"), money(t, "0", "USD"), money(t, "100", "USD"), financeEvidence,
	)
	if err != nil || finance.ClassificationEvidence == nil || finance.ImplicitRateEvidence == nil ||
		finance.ImplicitRateEvidence.Reference != rateEvidence.Reference {
		t.Fatalf("evidenced finance lease = %+v, %v", finance, err)
	}

	rateEvidence.Kind = LeaseDiscountRateIBR
	if _, err := NewFinanceLeaseContractWithEvidence(
		commencement, rateEvidence,
		[]LeasePayment{{DueDate: date(2027, 1, 1), Amount: money(t, "110", "USD")}},
		money(t, "0", "USD"), money(t, "0", "USD"), money(t, "100", "USD"), financeEvidence,
	); err != ErrInvalidLessorEvidence {
		t.Fatalf("IBR supplied as lessor implicit rate error = %v", err)
	}
}
