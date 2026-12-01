package ifrs16

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var ErrInvalidReassessmentEvidence = errors.New("invalid host-evidenced lease reassessment")

type LeaseReassessmentReason string

const (
	LeaseReassessmentIndexOrRate       LeaseReassessmentReason = "index_or_rate"
	LeaseReassessmentFloatingRate      LeaseReassessmentReason = "floating_interest_rate"
	LeaseReassessmentLeaseTerm         LeaseReassessmentReason = "lease_term"
	LeaseReassessmentPurchaseOption    LeaseReassessmentReason = "purchase_option"
	LeaseReassessmentResidualGuarantee LeaseReassessmentReason = "residual_value_guarantee"
)

type LeaseReassessmentRateBasis string

const (
	LeaseReassessmentOriginalRate LeaseReassessmentRateBasis = "original_discount_rate"
	LeaseReassessmentRevisedRate  LeaseReassessmentRateBasis = "revised_discount_rate"
)

// LeaseReassessmentAssessment records the host's dated reason for a change in
// lease cash flows. It does not decide whether the host's underlying judgment
// (for example, the revised lease term) is correct.
type LeaseReassessmentAssessment struct {
	LeaseReference    string
	EventReference    string
	Reason            LeaseReassessmentReason
	EffectiveDate     time.Time
	AssessmentDate    time.Time
	Source            string
	EvidenceReference string
	Rationale         string
}

type LeaseReassessmentInput struct {
	Assessment                  LeaseReassessmentAssessment
	Contract                    LeaseContract
	RemainingPayments           []LeasePayment
	LiabilityCarryingAmount     types.Money
	ROUCarryingAmount           types.Money
	RevisedDiscountRateEvidence *LeaseDiscountRateEvidence
}

type LeaseReassessmentResult struct {
	Assessment   LeaseReassessmentAssessment
	RateBasis    LeaseReassessmentRateBasis
	RateEvidence LeaseDiscountRateEvidence
	Measurement  ModificationResult
}

// EvaluateLeaseReassessment remeasures revised cash flows using the original
// rate for an index/rate or residual-value-guarantee change, and requires a
// revised evidenced rate for a floating-interest-rate, lease-term, or
// purchase-option reassessment. It creates a measurement result only; durable
// history and posting remain application responsibilities.
func EvaluateLeaseReassessment(input LeaseReassessmentInput) (LeaseReassessmentResult, error) {
	a := input.Assessment
	if strings.TrimSpace(input.Contract.Reference) == "" ||
		strings.TrimSpace(a.LeaseReference) != strings.TrimSpace(input.Contract.Reference) ||
		strings.TrimSpace(a.EventReference) == "" || a.EffectiveDate.IsZero() ||
		a.EffectiveDate.Before(input.Contract.CommencementDate) || a.AssessmentDate.IsZero() ||
		a.AssessmentDate.After(a.EffectiveDate) || strings.TrimSpace(a.Source) == "" ||
		strings.TrimSpace(a.EvidenceReference) == "" || strings.TrimSpace(a.Rationale) == "" {
		return LeaseReassessmentResult{}, ErrInvalidReassessmentEvidence
	}
	a.LeaseReference = strings.TrimSpace(a.LeaseReference)
	a.EventReference = strings.TrimSpace(a.EventReference)
	a.Source = strings.TrimSpace(a.Source)
	a.EvidenceReference = strings.TrimSpace(a.EvidenceReference)
	a.Rationale = strings.TrimSpace(a.Rationale)
	a.EffectiveDate = a.EffectiveDate.UTC()
	a.AssessmentDate = a.AssessmentDate.UTC()

	var rate decimal.Decimal
	var rateEvidence LeaseDiscountRateEvidence
	rateBasis := LeaseReassessmentOriginalRate
	switch a.Reason {
	case LeaseReassessmentIndexOrRate, LeaseReassessmentResidualGuarantee:
		if input.RevisedDiscountRateEvidence != nil || input.Contract.DiscountRateEvidence == nil ||
			!input.Contract.DiscountRateEvidence.AnnualRate.Equal(input.Contract.AnnualDiscountRate) {
			return LeaseReassessmentResult{}, fmt.Errorf("%w: original rate evidence is required and a revised rate is not permitted for %s", ErrInvalidReassessmentEvidence, a.Reason)
		}
		if err := validateLeaseDiscountRateEvidence(*input.Contract.DiscountRateEvidence, input.Contract.CommencementDate); err != nil {
			return LeaseReassessmentResult{}, fmt.Errorf("%w: original discount rate: %v", ErrInvalidReassessmentEvidence, err)
		}
		rate = input.Contract.AnnualDiscountRate
		rateEvidence = *input.Contract.DiscountRateEvidence
	case LeaseReassessmentFloatingRate, LeaseReassessmentLeaseTerm, LeaseReassessmentPurchaseOption:
		if input.RevisedDiscountRateEvidence == nil {
			return LeaseReassessmentResult{}, fmt.Errorf("%w: revised discount rate evidence is required for %s", ErrInvalidReassessmentEvidence, a.Reason)
		}
		if err := validateLeaseDiscountRateEvidence(*input.RevisedDiscountRateEvidence, a.EffectiveDate); err != nil {
			return LeaseReassessmentResult{}, fmt.Errorf("%w: revised discount rate: %v", ErrInvalidReassessmentEvidence, err)
		}
		rate = input.RevisedDiscountRateEvidence.AnnualRate
		rateEvidence = *input.RevisedDiscountRateEvidence
		rateBasis = LeaseReassessmentRevisedRate
	default:
		return LeaseReassessmentResult{}, fmt.Errorf("%w: unsupported reassessment reason %q", ErrInvalidReassessmentEvidence, a.Reason)
	}

	measurement, err := input.Contract.RecalculateModification(
		a.EffectiveDate, input.RemainingPayments, rate,
		input.LiabilityCarryingAmount, input.ROUCarryingAmount,
	)
	if err != nil {
		return LeaseReassessmentResult{}, fmt.Errorf("%w: remeasurement: %v", ErrInvalidReassessmentEvidence, err)
	}
	measurement.ModificationReference = a.EventReference
	measurement.AssessmentDate = a.AssessmentDate
	measurement.AssessmentSource = a.Source
	measurement.AssessmentReference = a.EvidenceReference
	measurement.DecisionRationale = a.Rationale
	measurement.RateEvidence = rateEvidence
	return LeaseReassessmentResult{
		Assessment: a, RateBasis: rateBasis, RateEvidence: rateEvidence, Measurement: measurement,
	}, nil
}
