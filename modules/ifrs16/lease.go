package ifrs16

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidContract         = errors.New("invalid lease contract")
	ErrInvalidPayment          = errors.New("invalid lease payment")
	ErrInvalidAccounts         = errors.New("invalid lease journal accounts")
	ErrInvalidCarrying         = errors.New("invalid lease carrying amount")
	ErrNegativeLiability       = errors.New("lease payment exceeds accrued liability")
	ErrDepreciationUnavail     = errors.New("no depreciation due for this period")
	ErrLeaseReferenceRequired  = errors.New("lease reference is required for entry generation")
	ErrInvalidDiscountEvidence = errors.New("invalid lease discount rate evidence")
)

type LeaseDiscountRateKind string

const (
	LeaseDiscountRateImplicit LeaseDiscountRateKind = "implicit"
	LeaseDiscountRateIBR      LeaseDiscountRateKind = "incremental_borrowing_rate"
)

// LeaseDiscountRateEvidence records the host's supported rate selection. The
// module applies the annual effective rate on an Actual/365 basis; it does not
// determine whether the implicit rate is readily determinable or select an IBR.
type LeaseDiscountRateEvidence struct {
	Kind               LeaseDiscountRateKind `json:"kind"`
	AnnualRate         decimal.Decimal       `json:"annual_rate"`
	Source             string                `json:"source"`
	Reference          string                `json:"reference"`
	SelectionRationale string                `json:"selection_rationale"`
	AssessmentDate     time.Time             `json:"assessment_date"`
	EffectiveFrom      time.Time             `json:"effective_from"`
	ValidUntil         time.Time             `json:"valid_until,omitempty"`
}

// LeaseInitialMeasurementEvidence contains the host's rate selection and any
// measured restoration provision included in the ROU asset at commencement.
type LeaseInitialMeasurementEvidence struct {
	DiscountRate                    LeaseDiscountRateEvidence `json:"discount_rate"`
	DismantlingProvision            types.Money               `json:"dismantling_provision"`
	DismantlingProvisionEvidenceRef string                    `json:"dismantling_provision_evidence_reference,omitempty"`
}

// LeasePayment is a contractual payment due on a specified date.
type LeasePayment struct {
	DueDate time.Time   `json:"due_date"`
	Amount  types.Money `json:"amount"`
}

// LeaseContract contains the inputs and calculated commencement balances for a lease.
type LeaseContract struct {
	Reference                       string                     `json:"reference,omitempty"`
	CommencementDate                time.Time                  `json:"commencement_date"`
	Currency                        string                     `json:"currency"`
	AnnualDiscountRate              decimal.Decimal            `json:"annual_discount_rate"`
	Payments                        []LeasePayment             `json:"payments"`
	InitialDirectCosts              types.Money                `json:"initial_direct_costs"`
	Prepayments                     types.Money                `json:"prepayments"`
	LeaseIncentives                 types.Money                `json:"lease_incentives"`
	DismantlingProvision            types.Money                `json:"dismantling_provision"`
	DismantlingProvisionEvidenceRef string                     `json:"dismantling_provision_evidence_reference,omitempty"`
	DiscountRateEvidence            *LeaseDiscountRateEvidence `json:"discount_rate_evidence,omitempty"`
	UsefulLifePeriods               int                        `json:"useful_life_periods"`
	InitialLeaseLiability           types.Money                `json:"initial_lease_liability"`
	InitialROUAsset                 types.Money                `json:"initial_rou_asset"`
}

// SchedulePeriod is one dated liability and ROU depreciation roll-forward.
type SchedulePeriod struct {
	LeaseReference          string
	Period                  int
	DueDate                 time.Time
	Payment                 types.Money
	OpeningLiability        types.Money
	InterestExpense         types.Money
	PrincipalReduction      types.Money
	ClosingLiability        types.Money
	ROUDepreciation         types.Money
	AccumulatedDepreciation types.Money
	ClosingROUAsset         types.Money
}

// WithReference returns a copy identified by the caller's stable contract key.
// The reference is required when generating journal drafts.
func (c LeaseContract) WithReference(reference string) LeaseContract {
	c.Reference = reference
	return c
}

// NewLeaseContract validates lease terms and calculates commencement balances.
func NewLeaseContract(
	commencementDate time.Time,
	annualDiscountRate decimal.Decimal,
	payments []LeasePayment,
	initialDirectCosts, prepayments, leaseIncentives types.Money,
	usefulLifePeriods int,
) (LeaseContract, error) {
	return newLeaseContract(commencementDate, annualDiscountRate, payments, initialDirectCosts,
		prepayments, leaseIncentives, usefulLifePeriods, nil)
}

// NewLeaseContractWithInitialMeasurementEvidence builds a lease contract with
// dated evidence for the host-selected discount rate and restoration provision.
// The discount rate is stored as an annual effective rate and discounted using
// Actual/365. A positive dismantling provision is included in the initial ROU.
func NewLeaseContractWithInitialMeasurementEvidence(
	commencementDate time.Time,
	evidence LeaseInitialMeasurementEvidence,
	payments []LeasePayment,
	initialDirectCosts, prepayments, leaseIncentives types.Money,
	usefulLifePeriods int,
) (LeaseContract, error) {
	if err := validateLeaseDiscountRateEvidence(evidence.DiscountRate, commencementDate); err != nil {
		return LeaseContract{}, err
	}
	if evidence.DismantlingProvision.IsNegative() ||
		(evidence.DismantlingProvision.Currency() == "" && !evidence.DismantlingProvision.Amount().IsZero()) ||
		(evidence.DismantlingProvision.Amount().IsPositive() && strings.TrimSpace(evidence.DismantlingProvisionEvidenceRef) == "") {
		return LeaseContract{}, fmt.Errorf("%w: dismantling provision", ErrInvalidContract)
	}
	return newLeaseContract(commencementDate, evidence.DiscountRate.AnnualRate, payments,
		initialDirectCosts, prepayments, leaseIncentives, usefulLifePeriods, &evidence)
}

func newLeaseContract(
	commencementDate time.Time,
	annualDiscountRate decimal.Decimal,
	payments []LeasePayment,
	initialDirectCosts, prepayments, leaseIncentives types.Money,
	usefulLifePeriods int,
	evidence *LeaseInitialMeasurementEvidence,
) (LeaseContract, error) {
	if commencementDate.IsZero() || len(payments) == 0 || annualDiscountRate.IsNegative() ||
		usefulLifePeriods < 0 {
		return LeaseContract{}, ErrInvalidContract
	}
	currency := initialDirectCosts.Currency()
	if currency == "" {
		currency = prepayments.Currency()
	}
	if currency == "" {
		currency = leaseIncentives.Currency()
	}
	if currency == "" && len(payments) != 0 {
		currency = payments[0].Amount.Currency()
	}
	if currency == "" {
		return LeaseContract{}, ErrInvalidContract
	}
	if err := validateNonnegativeMoney(initialDirectCosts, currency); err != nil {
		return LeaseContract{}, err
	}
	if err := validateNonnegativeMoney(prepayments, currency); err != nil {
		return LeaseContract{}, err
	}
	if err := validateNonnegativeMoney(leaseIncentives, currency); err != nil {
		return LeaseContract{}, err
	}
	dismantlingProvision, _ := types.NewMoney(decimal.Zero, currency)
	var rateEvidence *LeaseDiscountRateEvidence
	dismantlingEvidenceRef := ""
	if evidence != nil {
		if err := validateLeaseDiscountRateEvidence(evidence.DiscountRate, commencementDate); err != nil {
			return LeaseContract{}, err
		}
		provision := evidence.DismantlingProvision
		if provision.Currency() == "" && provision.Amount().IsZero() {
			provision, _ = types.NewMoney(decimal.Zero, currency)
		}
		if err := validateNonnegativeMoney(provision, currency); err != nil {
			return LeaseContract{}, fmt.Errorf("%w: dismantling provision", ErrInvalidContract)
		}
		if provision.Amount().IsPositive() && strings.TrimSpace(evidence.DismantlingProvisionEvidenceRef) == "" {
			return LeaseContract{}, fmt.Errorf("%w: dismantling provision evidence reference", ErrInvalidContract)
		}
		dismantlingProvision = provision
		dismantlingEvidenceRef = strings.TrimSpace(evidence.DismantlingProvisionEvidenceRef)
		discountEvidence := evidence.DiscountRate
		rateEvidence = &discountEvidence
	}

	copyPayments := append([]LeasePayment(nil), payments...)
	lastDate := commencementDate.UTC()
	for i := range copyPayments {
		payment := &copyPayments[i]
		if payment.DueDate.IsZero() || !payment.DueDate.After(lastDate) ||
			payment.Amount.Currency() != currency || !payment.Amount.Amount().IsPositive() {
			return LeaseContract{}, ErrInvalidPayment
		}
		if _, err := types.NewMoney(payment.Amount.Amount(), currency); err != nil {
			return LeaseContract{}, err
		}
		payment.DueDate = payment.DueDate.UTC()
		lastDate = payment.DueDate
	}

	liability, err := PresentValue(copyPayments, commencementDate, annualDiscountRate, currency)
	if err != nil {
		return LeaseContract{}, err
	}
	rou, err := liability.Add(initialDirectCosts)
	if err != nil {
		return LeaseContract{}, err
	}
	rou, err = rou.Add(prepayments)
	if err != nil {
		return LeaseContract{}, err
	}
	rou, err = rou.Subtract(leaseIncentives)
	if err != nil {
		return LeaseContract{}, err
	}
	rou, err = rou.Add(dismantlingProvision)
	if err != nil {
		return LeaseContract{}, err
	}
	if !rou.Amount().IsPositive() {
		return LeaseContract{}, ErrInvalidContract
	}

	return LeaseContract{
		CommencementDate:                commencementDate.UTC(),
		Currency:                        currency,
		AnnualDiscountRate:              annualDiscountRate,
		Payments:                        copyPayments,
		InitialDirectCosts:              initialDirectCosts,
		Prepayments:                     prepayments,
		LeaseIncentives:                 leaseIncentives,
		DismantlingProvision:            dismantlingProvision,
		DismantlingProvisionEvidenceRef: dismantlingEvidenceRef,
		DiscountRateEvidence:            rateEvidence,
		UsefulLifePeriods:               usefulLifePeriods,
		InitialLeaseLiability:           liability,
		InitialROUAsset:                 rou,
	}, nil
}

func validateLeaseDiscountRateEvidence(evidence LeaseDiscountRateEvidence, commencementDate time.Time) error {
	if commencementDate.IsZero() || evidence.AnnualRate.IsNegative() ||
		(evidence.Kind != LeaseDiscountRateImplicit && evidence.Kind != LeaseDiscountRateIBR) ||
		strings.TrimSpace(evidence.Source) == "" || strings.TrimSpace(evidence.Reference) == "" ||
		strings.TrimSpace(evidence.SelectionRationale) == "" || evidence.AssessmentDate.IsZero() ||
		evidence.AssessmentDate.After(commencementDate) || evidence.EffectiveFrom.IsZero() ||
		evidence.EffectiveFrom.After(commencementDate) ||
		(!evidence.ValidUntil.IsZero() && evidence.ValidUntil.Before(commencementDate)) {
		return ErrInvalidDiscountEvidence
	}
	return nil
}

// AmortizationSchedule returns the complete schedule without mutating the contract.
func (c LeaseContract) AmortizationSchedule() ([]SchedulePeriod, error) {
	return BuildAmortizationSchedule(c)
}

// ModificationResult describes remeasurement of the remaining lease at a modification date.
type ModificationResult struct {
	LeaseReference           string
	ModificationReference    string
	EffectiveDate            time.Time
	AssessmentDate           time.Time
	AssessmentSource         string
	AssessmentReference      string
	DecisionRationale        string
	RateEvidence             LeaseDiscountRateEvidence
	OldLeaseLiability        types.Money
	RemeasuredLiability      types.Money
	LiabilityAdjustment      types.Money
	OldROUAsset              types.Money
	NewROUAsset              types.Money
	ROUAdjustment            types.Money
	ROUDerecognized          types.Money
	ScopeReductionProportion decimal.Decimal
	TerminationGainLoss      types.Money
	ModificationGain         types.Money
	ModificationLoss         types.Money
	DiscountRate             decimal.Decimal
	RemainingPayments        []LeasePayment
}

// RecalculateModification remeasures the liability and adjusts the ROU for a non-separate modification.
// Any liability reduction beyond the remaining ROU carrying amount is recognized as a gain.
func (c LeaseContract) RecalculateModification(
	effectiveDate time.Time,
	remainingPayments []LeasePayment,
	newAnnualDiscountRate decimal.Decimal,
	liabilityCarryingAmount, rouCarryingAmount types.Money,
) (ModificationResult, error) {
	if effectiveDate.IsZero() || effectiveDate.Before(c.CommencementDate) || newAnnualDiscountRate.IsNegative() ||
		!validCarrying(liabilityCarryingAmount, c.Currency) ||
		!validCarrying(rouCarryingAmount, c.Currency) || len(remainingPayments) == 0 {
		return ModificationResult{}, ErrInvalidCarrying
	}
	payments, err := validateRemainingPayments(effectiveDate, remainingPayments, c.Currency)
	if err != nil {
		return ModificationResult{}, err
	}
	remeasured, err := PresentValue(payments, effectiveDate, newAnnualDiscountRate, c.Currency)
	if err != nil {
		return ModificationResult{}, err
	}
	delta, err := remeasured.Subtract(liabilityCarryingAmount)
	if err != nil {
		return ModificationResult{}, err
	}
	rouAdjustment := delta
	gain := mustZero(c.Currency)
	newROU := rouCarryingAmount
	if delta.Amount().IsNegative() && delta.Amount().Abs().GreaterThan(rouCarryingAmount.Amount()) {
		rouAdjustment, err = types.NewMoney(rouCarryingAmount.Amount().Neg(), c.Currency)
		if err != nil {
			return ModificationResult{}, err
		}
		gain, err = types.NewMoney(delta.Amount().Abs().Sub(rouCarryingAmount.Amount()), c.Currency)
		if err != nil {
			return ModificationResult{}, err
		}
		newROU = mustZero(c.Currency)
	} else {
		newROU, err = rouCarryingAmount.Add(rouAdjustment)
		if err != nil {
			return ModificationResult{}, err
		}
	}
	return ModificationResult{
		LeaseReference:      c.Reference,
		EffectiveDate:       effectiveDate.UTC(),
		OldLeaseLiability:   liabilityCarryingAmount,
		RemeasuredLiability: remeasured,
		LiabilityAdjustment: delta,
		OldROUAsset:         rouCarryingAmount,
		NewROUAsset:         newROU,
		ROUAdjustment:       rouAdjustment,
		ROUDerecognized:     mustZero(c.Currency),
		TerminationGainLoss: mustZero(c.Currency),
		ModificationGain:    gain,
		ModificationLoss:    mustZero(c.Currency),
		DiscountRate:        newAnnualDiscountRate,
		RemainingPayments:   payments,
	}, nil
}

// TerminationResult contains the derecognition amounts and resulting gain or loss.
type TerminationResult struct {
	LeaseReference        string
	TerminationReference  string
	EffectiveDate         time.Time
	AssessmentDate        time.Time
	AssessmentSource      string
	AssessmentEvidenceRef string
	DecisionRationale     string
	LeaseLiability        types.Money
	ROUAsset              types.Money
	SettlementPayment     types.Money
	TerminationGainLoss   types.Money // Positive is a gain; negative is a loss.
}

// EarlyTerminate derecognizes the remaining liability and ROU, recognizing the net settlement gain or loss.
func (c LeaseContract) EarlyTerminate(
	effectiveDate time.Time,
	liabilityCarryingAmount, rouCarryingAmount, settlementPayment types.Money,
) (TerminationResult, error) {
	if effectiveDate.IsZero() || effectiveDate.Before(c.CommencementDate) ||
		!validCarrying(liabilityCarryingAmount, c.Currency) ||
		!validCarrying(rouCarryingAmount, c.Currency) || !validCarrying(settlementPayment, c.Currency) {
		return TerminationResult{}, ErrInvalidCarrying
	}
	gainLoss := liabilityCarryingAmount.Amount().Sub(rouCarryingAmount.Amount()).Sub(settlementPayment.Amount())
	result, err := types.NewMoney(gainLoss, c.Currency)
	if err != nil {
		return TerminationResult{}, err
	}
	return TerminationResult{
		LeaseReference:      c.Reference,
		EffectiveDate:       effectiveDate.UTC(),
		LeaseLiability:      liabilityCarryingAmount,
		ROUAsset:            rouCarryingAmount,
		SettlementPayment:   settlementPayment,
		TerminationGainLoss: result,
	}, nil
}

func validateNonnegativeMoney(m types.Money, currency string) error {
	if m.Currency() != currency || m.IsNegative() {
		return fmt.Errorf("%w: currency or amount", ErrInvalidContract)
	}
	_, err := types.NewMoney(m.Amount(), currency)
	return err
}

func validateRemainingPayments(date time.Time, payments []LeasePayment, currency string) ([]LeasePayment, error) {
	result := append([]LeasePayment(nil), payments...)
	last := date.UTC()
	for i := range result {
		payment := &result[i]
		if payment.DueDate.IsZero() || !payment.DueDate.After(last) ||
			payment.Amount.Currency() != currency || !payment.Amount.Amount().IsPositive() {
			return nil, ErrInvalidPayment
		}
		payment.DueDate = payment.DueDate.UTC()
		last = payment.DueDate
	}
	return result, nil
}

func validCarrying(amount types.Money, currency string) bool {
	return amount.Currency() == currency && !amount.IsNegative()
}
