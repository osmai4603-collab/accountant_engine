package ifrs16

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var ErrInvalidModificationEvidence = errors.New("invalid host-evidenced lease modification")

type LeaseModificationDecision string

const (
	LeaseModificationSeparate    LeaseModificationDecision = "separate_lease"
	LeaseModificationNonSeparate LeaseModificationDecision = "non_separate"
)

// LeaseModificationAssessment stores the host's documented classification of
// a modification. The module routes the measurement but does not decide
// whether the added right of use and consideration qualify as a separate lease.
type LeaseModificationAssessment struct {
	LeaseReference        string                    `json:"lease_reference"`
	ModificationReference string                    `json:"modification_reference"`
	Decision              LeaseModificationDecision `json:"decision"`
	EffectiveDate         time.Time                 `json:"effective_date"`
	AssessmentDate        time.Time                 `json:"assessment_date"`
	Source                string                    `json:"source"`
	EvidenceReference     string                    `json:"evidence_reference"`
	Rationale             string                    `json:"rationale"`
}

type SeparateLeaseTerms struct {
	Reference          string
	Payments           []LeasePayment
	InitialDirectCosts types.Money
	Prepayments        types.Money
	LeaseIncentives    types.Money
	UsefulLifePeriods  int
	InitialMeasurement LeaseInitialMeasurementEvidence
}

type LeaseModificationInput struct {
	Assessment                  LeaseModificationAssessment
	ExistingLease               LeaseContract
	RemainingPayments           []LeasePayment
	RevisedDiscountRateEvidence *LeaseDiscountRateEvidence
	LiabilityCarryingAmount     types.Money
	ROUCarryingAmount           types.Money
	ScopeReductionProportion    decimal.Decimal
	SeparateLease               *SeparateLeaseTerms
}

type LeaseModificationEvaluation struct {
	Assessment               LeaseModificationAssessment
	ExistingLeaseUnchanged   bool
	NonSeparateRemeasurement *ModificationResult
	SeparateLease            *LeaseContract
}

// EvaluateLeaseModification validates host assessment evidence and dispatches
// the measurement path. A separate modification creates a new lease contract;
// a non-separate modification remeasures the existing lease using the supplied
// remaining payments, carrying amounts, and revised rate evidence.
func EvaluateLeaseModification(input LeaseModificationInput) (LeaseModificationEvaluation, error) {
	a := input.Assessment
	if input.ExistingLease.Reference == "" || strings.TrimSpace(a.LeaseReference) != input.ExistingLease.Reference ||
		strings.TrimSpace(a.ModificationReference) == "" || a.EffectiveDate.IsZero() ||
		a.EffectiveDate.Before(input.ExistingLease.CommencementDate) || a.AssessmentDate.IsZero() ||
		a.AssessmentDate.After(a.EffectiveDate) || strings.TrimSpace(a.Source) == "" ||
		strings.TrimSpace(a.EvidenceReference) == "" || strings.TrimSpace(a.Rationale) == "" {
		return LeaseModificationEvaluation{}, ErrInvalidModificationEvidence
	}
	a.LeaseReference = strings.TrimSpace(a.LeaseReference)
	a.ModificationReference = strings.TrimSpace(a.ModificationReference)
	a.Source = strings.TrimSpace(a.Source)
	a.EvidenceReference = strings.TrimSpace(a.EvidenceReference)
	a.Rationale = strings.TrimSpace(a.Rationale)
	a.EffectiveDate = a.EffectiveDate.UTC()
	a.AssessmentDate = a.AssessmentDate.UTC()

	switch a.Decision {
	case LeaseModificationSeparate:
		if input.SeparateLease == nil || input.RevisedDiscountRateEvidence != nil ||
			len(input.RemainingPayments) != 0 || input.LiabilityCarryingAmount.Currency() != "" ||
			input.ROUCarryingAmount.Currency() != "" {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: separate lease terms are required and existing-lease remeasurement inputs must be empty", ErrInvalidModificationEvidence)
		}
		terms := input.SeparateLease
		if strings.TrimSpace(terms.Reference) == "" || terms.Reference == input.ExistingLease.Reference {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: a distinct separate-lease reference is required", ErrInvalidModificationEvidence)
		}
		contract, err := NewLeaseContractWithInitialMeasurementEvidence(
			a.EffectiveDate, terms.InitialMeasurement, terms.Payments,
			terms.InitialDirectCosts, terms.Prepayments, terms.LeaseIncentives, terms.UsefulLifePeriods,
		)
		if err != nil {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: separate lease measurement: %v", ErrInvalidModificationEvidence, err)
		}
		contract.Reference = strings.TrimSpace(terms.Reference)
		return LeaseModificationEvaluation{
			Assessment: a, ExistingLeaseUnchanged: true, SeparateLease: &contract,
		}, nil
	case LeaseModificationNonSeparate:
		if input.SeparateLease != nil || input.RevisedDiscountRateEvidence == nil {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: non-separate assessment requires revised rate evidence and no separate-lease terms", ErrInvalidModificationEvidence)
		}
		if err := validateLeaseDiscountRateEvidence(*input.RevisedDiscountRateEvidence, a.EffectiveDate); err != nil {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: revised discount rate: %v", ErrInvalidModificationEvidence, err)
		}
		if input.ScopeReductionProportion.IsNegative() || input.ScopeReductionProportion.GreaterThan(decimal.NewFromInt(1)) ||
			input.ScopeReductionProportion.Equal(decimal.NewFromInt(1)) {
			return LeaseModificationEvaluation{}, fmt.Errorf("%w: scope reduction proportion must be zero or greater than zero and less than one", ErrInvalidModificationEvidence)
		}
		result, err := input.ExistingLease.RecalculateModification(
			a.EffectiveDate, input.RemainingPayments, input.RevisedDiscountRateEvidence.AnnualRate,
			input.LiabilityCarryingAmount, input.ROUCarryingAmount,
		)
		if err != nil {
			return LeaseModificationEvaluation{}, err
		}
		if input.ScopeReductionProportion.IsPositive() {
			if err := applyScopeReduction(&result, input.ScopeReductionProportion); err != nil {
				return LeaseModificationEvaluation{}, err
			}
		}
		result.AssessmentSource = a.Source
		result.AssessmentReference = a.EvidenceReference
		result.ModificationReference = a.ModificationReference
		result.AssessmentDate = a.AssessmentDate
		result.DecisionRationale = a.Rationale
		result.RateEvidence = *input.RevisedDiscountRateEvidence
		return LeaseModificationEvaluation{
			Assessment: a, NonSeparateRemeasurement: &result,
		}, nil
	default:
		return LeaseModificationEvaluation{}, fmt.Errorf("%w: unsupported decision %q", ErrInvalidModificationEvidence, a.Decision)
	}
}

func applyScopeReduction(result *ModificationResult, proportion decimal.Decimal) error {
	if result == nil || result.OldLeaseLiability.Currency() == "" || proportion.IsNegative() ||
		!proportion.IsPositive() || !proportion.LessThan(decimal.NewFromInt(1)) {
		return ErrInvalidModificationEvidence
	}
	currency := result.OldLeaseLiability.Currency()
	minorUnits := int32(types.CurrencyMinorUnit(currency))
	removedLiability, err := types.NewMoney(result.OldLeaseLiability.Amount().Mul(proportion).Round(minorUnits), currency)
	if err != nil {
		return err
	}
	removedROU, err := types.NewMoney(result.OldROUAsset.Amount().Mul(proportion).Round(minorUnits), currency)
	if err != nil {
		return err
	}
	remainingLiability, err := result.OldLeaseLiability.Subtract(removedLiability)
	if err != nil {
		return err
	}
	remainingROU, err := result.OldROUAsset.Subtract(removedROU)
	if err != nil {
		return err
	}
	terminationGainLoss, err := removedLiability.Subtract(removedROU)
	if err != nil {
		return err
	}
	continuingAdjustment, err := result.RemeasuredLiability.Subtract(remainingLiability)
	if err != nil {
		return err
	}
	continuingROUAdjustment := continuingAdjustment
	remeasurementGain := decimal.Zero
	if continuingAdjustment.IsNegative() && continuingAdjustment.Amount().Abs().GreaterThan(remainingROU.Amount()) {
		continuingROUAdjustment, err = types.NewMoney(remainingROU.Amount().Neg(), currency)
		if err != nil {
			return err
		}
		remeasurementGain = continuingAdjustment.Amount().Abs().Sub(remainingROU.Amount())
	}
	newROU, err := remainingROU.Add(continuingROUAdjustment)
	if err != nil {
		return err
	}
	totalROUAdjustment, err := newROU.Subtract(result.OldROUAsset)
	if err != nil {
		return err
	}
	netGainLoss := terminationGainLoss.Amount().Add(remeasurementGain)
	gain, loss := mustZero(currency), mustZero(currency)
	if netGainLoss.IsPositive() {
		gain, err = types.NewMoney(netGainLoss, currency)
	} else if netGainLoss.IsNegative() {
		loss, err = types.NewMoney(netGainLoss.Abs(), currency)
	}
	if err != nil {
		return err
	}
	result.ROUDerecognized = removedROU
	result.ScopeReductionProportion = proportion
	result.TerminationGainLoss = terminationGainLoss
	result.NewROUAsset = newROU
	result.ROUAdjustment = totalROUAdjustment
	result.ModificationGain = gain
	result.ModificationLoss = loss
	return nil
}
