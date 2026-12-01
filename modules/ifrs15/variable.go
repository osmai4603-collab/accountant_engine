package ifrs15

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidVariableConsideration = errors.New("invalid variable consideration")
	ErrVariableConstraintExceeded   = errors.New("constrained amount exceeds estimated variable consideration")
	ErrInvalidProbabilitySum        = errors.New("probabilities must sum to 1.0")
)

type VariableEstimationMethod string

const (
	ExpectedValue    VariableEstimationMethod = "expected_value"
	MostLikelyAmount VariableEstimationMethod = "most_likely_amount"
)

type ConsiderationOutcome struct {
	Amount      types.Money     `json:"amount"`
	Probability decimal.Decimal `json:"probability"`
	Description string          `json:"description,omitempty"`
}

type VariableConsiderationEstimate struct {
	Method                   VariableEstimationMethod `json:"method"`
	Outcomes                 []ConsiderationOutcome   `json:"outcomes"`
	EstimatedAmount          types.Money              `json:"estimated_amount"`
	UnroundedEstimatedAmount decimal.Decimal          `json:"unrounded_estimated_amount"`
	RoundingAdjustment       decimal.Decimal          `json:"rounding_adjustment"`
	IsConstrained            bool                     `json:"is_constrained"`
	ConstrainedLimit         types.Money              `json:"constrained_limit,omitempty"`
	ConstraintReason         string                   `json:"constraint_reason,omitempty"`
	FinalAmount              types.Money              `json:"final_amount"`
	AsOfDate                 time.Time                `json:"as_of_date"`
	Source                   string                   `json:"source,omitempty"`
	EvidenceReference        string                   `json:"evidence_reference,omitempty"`
	ReassessmentTrigger      string                   `json:"reassessment_trigger,omitempty"`
	PreviousFinalAmount      *types.Money             `json:"previous_final_amount,omitempty"`
	ChangeFromPrevious       types.Money              `json:"change_from_previous,omitempty"`
}

// VariableConsiderationEvidence identifies the host evidence and reporting
// event for an estimate. It does not replace the host's constraint judgment.
type VariableConsiderationEvidence struct {
	Source              string
	EvidenceReference   string
	ReassessmentTrigger string
}

// EstimateVariableConsideration calculates variable consideration using either
// Expected Value or Most Likely Amount, applies the host-selected constraint,
// and records the rounded and unrounded estimate amounts.
func EstimateVariableConsideration(
	method VariableEstimationMethod,
	outcomes []ConsiderationOutcome,
	isConstrained bool,
	constrainedLimit types.Money,
	constraintReason string,
	asOfDate time.Time,
	evidence ...VariableConsiderationEvidence,
) (VariableConsiderationEstimate, error) {
	if len(outcomes) == 0 {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: at least one outcome is required", ErrInvalidVariableConsideration)
	}
	if method != ExpectedValue && method != MostLikelyAmount {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: unsupported estimation method %q", ErrInvalidVariableConsideration, method)
	}
	if asOfDate.IsZero() {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: assessment date is required", ErrInvalidVariableConsideration)
	}
	if len(evidence) > 1 {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: at most one evidence record is allowed", ErrInvalidVariableConsideration)
	}
	currency := outcomes[0].Amount.Currency()
	if currency == "" {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: outcome currency is empty", ErrInvalidVariableConsideration)
	}

	probSum := decimal.Zero
	for i, outcome := range outcomes {
		if outcome.Amount.Currency() != currency {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: mixed currencies in outcomes", ErrInvalidVariableConsideration)
		}
		if outcome.Amount.IsNegative() {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: outcome %d has negative amount", ErrInvalidVariableConsideration, i)
		}
		if outcome.Probability.IsNegative() || outcome.Probability.GreaterThan(decimal.NewFromInt(1)) {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: probability must be between 0 and 1", ErrInvalidVariableConsideration)
		}
		probSum = probSum.Add(outcome.Probability)
	}

	// Probabilities must sum to 1.0 (with a small numerical tolerance for rounding: 0.0001)
	diff := probSum.Sub(decimal.NewFromInt(1)).Abs()
	if diff.GreaterThan(decimal.RequireFromString("0.0001")) {
		return VariableConsiderationEstimate{}, fmt.Errorf("%w: sum is %s", ErrInvalidProbabilitySum, probSum)
	}

	var estimated types.Money
	unroundedEstimated := decimal.Zero
	switch method {
	case ExpectedValue:
		weightedTotal := decimal.Zero
		for _, outcome := range outcomes {
			weighted := outcome.Amount.Amount().Mul(outcome.Probability)
			weightedTotal = weightedTotal.Add(weighted)
		}
		minorUnits := types.CurrencyMinorUnit(currency)
		roundedAmount := weightedTotal.RoundBank(minorUnits)
		var err error
		estimated, err = types.NewMoney(roundedAmount, currency)
		if err != nil {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: %v", ErrInvalidVariableConsideration, err)
		}
		unroundedEstimated = weightedTotal

	case MostLikelyAmount:
		maxProb := decimal.NewFromInt(-1)
		selectedIdx := 0
		for i, outcome := range outcomes {
			if outcome.Probability.GreaterThan(maxProb) {
				maxProb = outcome.Probability
				selectedIdx = i
			}
		}
		estimated = outcomes[selectedIdx].Amount
		unroundedEstimated = estimated.Amount()
	}
	roundingAdjustment := estimated.Amount().Sub(unroundedEstimated)

	finalAmount := estimated
	if isConstrained {
		if constrainedLimit.Currency() != currency {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: constrained limit currency mismatch", ErrInvalidVariableConsideration)
		}
		if constrainedLimit.IsNegative() {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: constrained limit cannot be negative", ErrInvalidVariableConsideration)
		}
		if constrainedLimit.GreaterThan(estimated) {
			return VariableConsiderationEstimate{}, fmt.Errorf("%w: limit %s exceeds estimated %s", ErrVariableConstraintExceeded, constrainedLimit.Amount(), estimated.Amount())
		}
		finalAmount = constrainedLimit
	}

	result := VariableConsiderationEstimate{
		Method:                   method,
		Outcomes:                 append([]ConsiderationOutcome(nil), outcomes...),
		EstimatedAmount:          estimated,
		UnroundedEstimatedAmount: unroundedEstimated,
		RoundingAdjustment:       roundingAdjustment,
		IsConstrained:            isConstrained,
		ConstrainedLimit:         constrainedLimit,
		ConstraintReason:         constraintReason,
		FinalAmount:              finalAmount,
		AsOfDate:                 asOfDate,
	}
	if len(evidence) == 1 {
		result.Source = strings.TrimSpace(evidence[0].Source)
		result.EvidenceReference = strings.TrimSpace(evidence[0].EvidenceReference)
		result.ReassessmentTrigger = strings.TrimSpace(evidence[0].ReassessmentTrigger)
	}
	return result, nil
}

func (e VariableConsiderationEstimate) validateForAssessment() error {
	if (e.Method != ExpectedValue && e.Method != MostLikelyAmount) || len(e.Outcomes) == 0 ||
		e.AsOfDate.IsZero() || strings.TrimSpace(e.Source) == "" ||
		strings.TrimSpace(e.EvidenceReference) == "" || strings.TrimSpace(e.ReassessmentTrigger) == "" {
		return fmt.Errorf("%w: method, outcomes, date, source, evidence, and reassessment trigger are required", ErrInvalidVariableConsideration)
	}
	currency := e.Outcomes[0].Amount.Currency()
	if currency == "" || e.EstimatedAmount.Currency() != currency || e.FinalAmount.Currency() != currency ||
		e.EstimatedAmount.IsNegative() || e.FinalAmount.IsNegative() {
		return fmt.Errorf("%w: outcome, estimate, and final amount currencies must match and amounts must be non-negative", ErrInvalidVariableConsideration)
	}
	probabilityTotal := decimal.Zero
	weightedTotal := decimal.Zero
	selected := e.Outcomes[0]
	for i, outcome := range e.Outcomes {
		if outcome.Amount.Currency() != currency || outcome.Amount.IsNegative() ||
			outcome.Probability.IsNegative() || outcome.Probability.GreaterThan(decimal.NewFromInt(1)) {
			return fmt.Errorf("%w: invalid outcome %d", ErrInvalidVariableConsideration, i)
		}
		probabilityTotal = probabilityTotal.Add(outcome.Probability)
		weightedTotal = weightedTotal.Add(outcome.Amount.Amount().Mul(outcome.Probability))
		if outcome.Probability.GreaterThan(selected.Probability) {
			selected = outcome
		}
	}
	if probabilityTotal.Sub(decimal.NewFromInt(1)).Abs().GreaterThan(decimal.RequireFromString("0.0001")) {
		return ErrInvalidProbabilitySum
	}
	var expected types.Money
	unroundedExpected := decimal.Zero
	var err error
	if e.Method == ExpectedValue {
		unroundedExpected = weightedTotal
		expected, err = types.NewMoney(unroundedExpected.RoundBank(types.CurrencyMinorUnit(currency)), currency)
	} else {
		expected = selected.Amount
		unroundedExpected = selected.Amount.Amount()
	}
	if err != nil || !expected.Equal(e.EstimatedAmount) {
		return fmt.Errorf("%w: estimated amount does not match supplied outcomes", ErrInvalidVariableConsideration)
	}
	if !e.UnroundedEstimatedAmount.Equal(unroundedExpected) ||
		!e.RoundingAdjustment.Equal(expected.Amount().Sub(unroundedExpected)) {
		return fmt.Errorf("%w: estimated amount rounding does not match supplied outcomes", ErrInvalidVariableConsideration)
	}
	if e.IsConstrained {
		if e.ConstrainedLimit.Currency() != currency || e.ConstrainedLimit.IsNegative() ||
			e.ConstrainedLimit.GreaterThan(e.EstimatedAmount) || strings.TrimSpace(e.ConstraintReason) == "" ||
			!e.FinalAmount.Equal(e.ConstrainedLimit) {
			return fmt.Errorf("%w: constrained estimate is inconsistent", ErrInvalidVariableConsideration)
		}
	} else if !e.FinalAmount.Equal(e.EstimatedAmount) {
		return fmt.Errorf("%w: unconstrained final amount must equal the estimate", ErrInvalidVariableConsideration)
	}
	return nil
}

// ReassessVariableConsideration updates the transaction price and allocation
// from a dated, evidenced estimate. The contract retains each prior estimate
// and the movement from the immediately preceding estimate.
func ReassessVariableConsideration(contract Contract, fixedPrice types.Money, newEstimate VariableConsiderationEstimate) (Contract, error) {
	if err := contract.Validate(); err != nil {
		return Contract{}, err
	}
	if err := newEstimate.validateForAssessment(); err != nil {
		return Contract{}, err
	}
	currency := contract.Currency
	if fixedPrice.Currency() != currency || fixedPrice.IsNegative() {
		return Contract{}, fmt.Errorf("%w: invalid fixed price component", ErrInvalidAmount)
	}
	if newEstimate.FinalAmount.Currency() != currency || newEstimate.FinalAmount.IsNegative() {
		return Contract{}, fmt.Errorf("%w: invalid variable consideration estimate", ErrInvalidVariableConsideration)
	}
	if history := contract.VariableConsiderationHistory; len(history) > 0 {
		previous := history[len(history)-1]
		if !newEstimate.AsOfDate.After(previous.AsOfDate) {
			return Contract{}, fmt.Errorf("%w: reassessment date must be after the previous estimate", ErrInvalidVariableConsideration)
		}
		previousAmount := previous.FinalAmount
		change, err := newEstimate.FinalAmount.Subtract(previousAmount)
		if err != nil {
			return Contract{}, err
		}
		newEstimate.PreviousFinalAmount = &previousAmount
		newEstimate.ChangeFromPrevious = change
	} else {
		zero, err := types.Zero(currency)
		if err != nil {
			return Contract{}, err
		}
		newEstimate.PreviousFinalAmount = nil
		newEstimate.ChangeFromPrevious = zero
	}

	updatedPrice, err := fixedPrice.Add(newEstimate.FinalAmount)
	if err != nil {
		return Contract{}, err
	}
	if !updatedPrice.Amount().IsPositive() {
		return Contract{}, ErrInvalidAmount
	}
	if contract.RecognizedAmount.GreaterThan(updatedPrice) {
		return Contract{}, fmt.Errorf("%w: updated transaction price (%s) is less than already recognized revenue (%s)",
			ErrRecognitionExceeded, updatedPrice.Amount(), contract.RecognizedAmount.Amount())
	}

	// Reallocate updated transaction price across obligations based on original relative standalone prices
	newAllocations, err := AllocateTransactionPrice(updatedPrice, contract.Obligations)
	if err != nil {
		return Contract{}, err
	}

	contract.TransactionPrice = updatedPrice
	contract.AllocatedPrices = newAllocations
	contract.Status = ContractStatusModified
	contract.VariableConsiderationHistory = append(
		cloneVariableEstimateHistory(contract.VariableConsiderationHistory),
		cloneVariableEstimate(newEstimate),
	)
	if err := contract.Validate(); err != nil {
		return Contract{}, err
	}
	return cloneContract(contract), nil
}

func cloneVariableEstimate(estimate VariableConsiderationEstimate) VariableConsiderationEstimate {
	estimate.Outcomes = append([]ConsiderationOutcome(nil), estimate.Outcomes...)
	if estimate.PreviousFinalAmount != nil {
		previous := *estimate.PreviousFinalAmount
		estimate.PreviousFinalAmount = &previous
	}
	return estimate
}

func cloneVariableEstimateHistory(history []VariableConsiderationEstimate) []VariableConsiderationEstimate {
	if history == nil {
		return nil
	}
	cloned := make([]VariableConsiderationEstimate, len(history))
	for i, estimate := range history {
		cloned[i] = cloneVariableEstimate(estimate)
	}
	return cloned
}
