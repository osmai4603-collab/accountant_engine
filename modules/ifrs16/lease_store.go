package ifrs16

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrLeaseContractNotFound       = errors.New("IFRS 16 lease contract not found")
	ErrLeaseContractAlreadyDeleted = errors.New("IFRS 16 lease contract was deleted and cannot be replaced")
	ErrLeaseCompanyRequired        = errors.New("IFRS 16 company ID is required")
)

// LeaseContractStore persists lessee lease contract snapshots by company and
// their stable reference. Implementations must isolate companies and retain
// deletion evidence instead of reusing a deleted reference.
type LeaseContractStore interface {
	SaveLeaseContract(context.Context, uuid.UUID, LeaseContract) error
	GetLeaseContract(context.Context, uuid.UUID, string) (LeaseContract, error)
	ListLeaseContracts(context.Context, uuid.UUID) ([]LeaseContract, error)
	DeleteLeaseContract(context.Context, uuid.UUID, string) error
}

// Validate recomputes a contract's commencement measurements and rejects
// snapshots whose stored balances no longer agree with their original inputs.
func (c LeaseContract) Validate() error {
	if strings.TrimSpace(c.Reference) == "" {
		return fmt.Errorf("%w: stable reference is required", ErrInvalidContract)
	}
	var recomputed LeaseContract
	var err error
	if c.DiscountRateEvidence != nil {
		evidence := LeaseInitialMeasurementEvidence{
			DiscountRate:                    *c.DiscountRateEvidence,
			DismantlingProvision:            c.DismantlingProvision,
			DismantlingProvisionEvidenceRef: c.DismantlingProvisionEvidenceRef,
		}
		recomputed, err = NewLeaseContractWithInitialMeasurementEvidence(
			c.CommencementDate, evidence, c.Payments,
			c.InitialDirectCosts, c.Prepayments, c.LeaseIncentives, c.UsefulLifePeriods,
		)
	} else {
		if c.DismantlingProvision.Amount().IsPositive() || strings.TrimSpace(c.DismantlingProvisionEvidenceRef) != "" {
			return fmt.Errorf("%w: restoration provision requires discount-rate evidence constructor", ErrInvalidContract)
		}
		recomputed, err = NewLeaseContract(
			c.CommencementDate, c.AnnualDiscountRate, c.Payments,
			c.InitialDirectCosts, c.Prepayments, c.LeaseIncentives, c.UsefulLifePeriods,
		)
	}
	if err != nil {
		return err
	}
	if c.Currency != recomputed.Currency || !c.CommencementDate.Equal(recomputed.CommencementDate) ||
		!c.AnnualDiscountRate.Equal(recomputed.AnnualDiscountRate) ||
		!c.InitialLeaseLiability.Equal(recomputed.InitialLeaseLiability) ||
		!c.InitialROUAsset.Equal(recomputed.InitialROUAsset) ||
		!c.InitialDirectCosts.Equal(recomputed.InitialDirectCosts) ||
		!c.Prepayments.Equal(recomputed.Prepayments) || !c.LeaseIncentives.Equal(recomputed.LeaseIncentives) ||
		!c.DismantlingProvision.Equal(recomputed.DismantlingProvision) || c.UsefulLifePeriods != recomputed.UsefulLifePeriods ||
		len(c.Payments) != len(recomputed.Payments) {
		return fmt.Errorf("%w: stored measurements differ from supplied lease terms", ErrInvalidContract)
	}
	for i := range c.Payments {
		if !c.Payments[i].DueDate.Equal(recomputed.Payments[i].DueDate) ||
			!c.Payments[i].Amount.Equal(recomputed.Payments[i].Amount) {
			return fmt.Errorf("%w: payment %d differs from validated terms", ErrInvalidContract, i)
		}
	}
	if c.DiscountRateEvidence != nil && (c.DiscountRateEvidence.Kind != recomputed.DiscountRateEvidence.Kind ||
		!c.DiscountRateEvidence.AnnualRate.Equal(recomputed.DiscountRateEvidence.AnnualRate) ||
		c.DiscountRateEvidence.Source != recomputed.DiscountRateEvidence.Source ||
		c.DiscountRateEvidence.Reference != recomputed.DiscountRateEvidence.Reference ||
		c.DiscountRateEvidence.SelectionRationale != recomputed.DiscountRateEvidence.SelectionRationale ||
		!c.DiscountRateEvidence.AssessmentDate.Equal(recomputed.DiscountRateEvidence.AssessmentDate) ||
		!c.DiscountRateEvidence.EffectiveFrom.Equal(recomputed.DiscountRateEvidence.EffectiveFrom) ||
		!c.DiscountRateEvidence.ValidUntil.Equal(recomputed.DiscountRateEvidence.ValidUntil)) {
		return fmt.Errorf("%w: discount rate provenance mismatch", ErrInvalidContract)
	}
	return nil
}
