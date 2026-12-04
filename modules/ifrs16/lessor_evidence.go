package ifrs16

import (
	"errors"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
)

var ErrInvalidLessorEvidence = errors.New("invalid host-evidenced lessor classification or rate")

func NewOperatingLeaseContractWithEvidence(
	commencementDate time.Time,
	payments []LeasePayment,
	assetCost, initialDirectCosts types.Money,
	depreciationPeriods int,
	evidence LessorClassificationEvidence,
) (OperatingLeaseContract, error) {
	if err := validateLessorClassificationEvidence(evidence, LessorOperatingLease, commencementDate); err != nil {
		return OperatingLeaseContract{}, err
	}
	contract, err := NewOperatingLeaseContract(
		commencementDate, payments, assetCost, initialDirectCosts, depreciationPeriods,
	)
	if err != nil {
		return OperatingLeaseContract{}, err
	}
	evidence = normalizeLessorClassificationEvidence(evidence)
	contract.ClassificationEvidence = &evidence
	return contract, nil
}

func NewFinanceLeaseContractWithEvidence(
	commencementDate time.Time,
	rateEvidence LeaseDiscountRateEvidence,
	payments []LeasePayment,
	unguaranteedResidual, initialDirectCosts, assetCarryingAmount types.Money,
	classificationEvidence LessorClassificationEvidence,
) (FinanceLeaseContract, error) {
	if err := validateLessorClassificationEvidence(classificationEvidence, LessorFinanceLease, commencementDate); err != nil {
		return FinanceLeaseContract{}, err
	}
	if rateEvidence.Kind != LeaseDiscountRateImplicit || validateLeaseDiscountRateEvidence(rateEvidence, commencementDate) != nil {
		return FinanceLeaseContract{}, ErrInvalidLessorEvidence
	}
	contract, err := NewFinanceLeaseContract(
		commencementDate, rateEvidence.AnnualRate, payments,
		unguaranteedResidual, initialDirectCosts, assetCarryingAmount,
	)
	if err != nil {
		return FinanceLeaseContract{}, err
	}
	classificationEvidence = normalizeLessorClassificationEvidence(classificationEvidence)
	rateEvidence = normalizeLeaseDiscountRateEvidence(rateEvidence)
	contract.ClassificationEvidence = &classificationEvidence
	contract.ImplicitRateEvidence = &rateEvidence
	return contract, nil
}

func validateLessorClassificationEvidence(
	evidence LessorClassificationEvidence,
	expected LessorLeaseClassification,
	commencementDate time.Time,
) error {
	if commencementDate.IsZero() || evidence.Decision != expected ||
		strings.TrimSpace(evidence.Source) == "" || strings.TrimSpace(evidence.Reference) == "" ||
		evidence.AssessmentDate.IsZero() || evidence.AssessmentDate.After(commencementDate) ||
		strings.TrimSpace(evidence.Rationale) == "" {
		return ErrInvalidLessorEvidence
	}
	return nil
}

func normalizeLessorClassificationEvidence(evidence LessorClassificationEvidence) LessorClassificationEvidence {
	evidence.Source = strings.TrimSpace(evidence.Source)
	evidence.Reference = strings.TrimSpace(evidence.Reference)
	evidence.Rationale = strings.TrimSpace(evidence.Rationale)
	evidence.AssessmentDate = evidence.AssessmentDate.UTC()
	return evidence
}

func normalizeLeaseDiscountRateEvidence(evidence LeaseDiscountRateEvidence) LeaseDiscountRateEvidence {
	evidence.Source = strings.TrimSpace(evidence.Source)
	evidence.Reference = strings.TrimSpace(evidence.Reference)
	evidence.SelectionRationale = strings.TrimSpace(evidence.SelectionRationale)
	evidence.AssessmentDate = evidence.AssessmentDate.UTC()
	evidence.EffectiveFrom = evidence.EffectiveFrom.UTC()
	if !evidence.ValidUntil.IsZero() {
		evidence.ValidUntil = evidence.ValidUntil.UTC()
	}
	return evidence
}
