package ifrs15

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrIPLicenseLifecycleInvalid = errors.New("invalid IFRS 15 IP license lifecycle")
	ErrIPLicenseCanceled         = errors.New("IP license was canceled on or before the assessment date")
	ErrIPLicensePeriodConflict   = errors.New("IP license assessment period overlaps a recorded period")
)

// IPLicenseAssessmentRecord preserves each dated assessment, including
// reassessments of the same sales period.
type IPLicenseAssessmentRecord struct {
	Input  IPLicenseInput  `json:"input"`
	Result IPLicenseResult `json:"result"`
}

// IPLicenseCancellation records a host-approved termination. Cancellation
// changes lifecycle eligibility; it does not itself reverse posted revenue.
type IPLicenseCancellation struct {
	EffectiveDate time.Time `json:"effective_date"`
	Source        string    `json:"source"`
	EvidenceRef   string    `json:"evidence_reference"`
	Reason        string    `json:"reason"`
}

// IPLicenseLifecycle retains period assessments and an optional cancellation.
// The host remains responsible for the cancellation judgment and posting any
// required accounting adjustment through its application.
type IPLicenseLifecycle struct {
	ContractID   uuid.UUID                   `json:"contract_id"`
	LicenseType  IPLicenseType               `json:"license_type"`
	Currency     string                      `json:"currency"`
	Assessments  []IPLicenseAssessmentRecord `json:"assessments"`
	Cancellation *IPLicenseCancellation      `json:"cancellation,omitempty"`
}

// IPLicenseAssessmentChange reports the period movement produced by starting
// or reassessing a license. Negative movements are valid and must be evaluated
// by the host for an accounting adjustment.
type IPLicenseAssessmentChange struct {
	Lifecycle          IPLicenseLifecycle
	Assessment         IPLicenseResult
	FixedRevenueChange decimal.Decimal
	RoyaltyChange      decimal.Decimal
	TotalRevenueChange decimal.Decimal
}

// StartIPLicenseLifecycle evaluates and records the first dated assessment.
func StartIPLicenseLifecycle(input IPLicenseInput) (IPLicenseAssessmentChange, error) {
	if err := validateIPLicensePeriod(input); err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	result, err := EvaluateIPLicense(input)
	if err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	lifecycle := IPLicenseLifecycle{
		ContractID:  input.ContractID,
		LicenseType: input.LicenseType,
		Currency:    input.Currency,
		Assessments: []IPLicenseAssessmentRecord{{Input: input, Result: result}},
	}
	return IPLicenseAssessmentChange{
		Lifecycle: lifecycle, Assessment: result,
		FixedRevenueChange: result.FixedRevenue,
		RoyaltyChange:      result.RoyaltyRevenue,
		TotalRevenueChange: result.TotalRevenue,
	}, nil
}

// ReassessIPLicense records a later evidenced assessment. Reassessment may
// revise a previously reported sales period or add a non-overlapping period.
// SalesUsageBase is period-specific; FixedRevenue follows the cumulative
// progress measure returned by EvaluateIPLicense.
func (lifecycle IPLicenseLifecycle) ReassessIPLicense(input IPLicenseInput) (IPLicenseAssessmentChange, error) {
	if err := lifecycle.Validate(); err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	if err := validateIPLicensePeriod(input); err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	if lifecycle.Cancellation != nil && !dateOnly(input.AssessmentEffectiveDate).Before(dateOnly(lifecycle.Cancellation.EffectiveDate)) {
		return IPLicenseAssessmentChange{}, ErrIPLicenseCanceled
	}
	first := lifecycle.Assessments[0].Input
	last := lifecycle.Assessments[len(lifecycle.Assessments)-1]
	if input.ContractID != lifecycle.ContractID || input.LicenseType != lifecycle.LicenseType ||
		input.Currency != lifecycle.Currency || !input.FixedFee.Equal(first.FixedFee) ||
		!input.RoyaltyRate.Equal(first.RoyaltyRate) ||
		!dateOnly(input.AssessmentEffectiveDate).After(dateOnly(last.Input.AssessmentEffectiveDate)) {
		return IPLicenseAssessmentChange{}, ErrIPLicenseLifecycleInvalid
	}
	if err := validateIPLicensePeriodCompatibility(lifecycle.Assessments, input); err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	result, err := EvaluateIPLicense(input)
	if err != nil {
		return IPLicenseAssessmentChange{}, err
	}

	previousRoyaltyTotal := lifecycle.totalRoyaltyByPeriod()
	previousFixedRevenue := last.Result.FixedRevenue
	updated := cloneIPLicenseLifecycle(lifecycle)
	updated.Assessments = append(updated.Assessments, IPLicenseAssessmentRecord{Input: input, Result: result})
	if err := updated.Validate(); err != nil {
		return IPLicenseAssessmentChange{}, err
	}
	fixedChange := result.FixedRevenue.Sub(previousFixedRevenue)
	royaltyChange := updated.totalRoyaltyByPeriod().Sub(previousRoyaltyTotal)
	return IPLicenseAssessmentChange{
		Lifecycle: updated, Assessment: result,
		FixedRevenueChange: fixedChange,
		RoyaltyChange:      royaltyChange,
		TotalRevenueChange: fixedChange.Add(royaltyChange),
	}, nil
}

// CancelIPLicense records a dated, evidenced cancellation after the latest
// assessment. It prevents later revenue assessments but does not reverse
// posted amounts; the host must decide and post any required adjustment.
func (lifecycle IPLicenseLifecycle) CancelIPLicense(
	effectiveDate time.Time,
	source, evidenceReference, reason string,
) (IPLicenseLifecycle, error) {
	if err := lifecycle.Validate(); err != nil {
		return IPLicenseLifecycle{}, err
	}
	if lifecycle.Cancellation != nil || effectiveDate.IsZero() ||
		!dateOnly(effectiveDate).After(dateOnly(lifecycle.Assessments[len(lifecycle.Assessments)-1].Input.AssessmentEffectiveDate)) ||
		strings.TrimSpace(source) == "" || strings.TrimSpace(evidenceReference) == "" || strings.TrimSpace(reason) == "" {
		return IPLicenseLifecycle{}, ErrIPLicenseLifecycleInvalid
	}
	updated := cloneIPLicenseLifecycle(lifecycle)
	updated.Cancellation = &IPLicenseCancellation{
		EffectiveDate: effectiveDate.UTC(), Source: strings.TrimSpace(source),
		EvidenceRef: strings.TrimSpace(evidenceReference), Reason: strings.TrimSpace(reason),
	}
	return updated, nil
}

func (lifecycle IPLicenseLifecycle) Validate() error {
	if lifecycle.ContractID == uuid.Nil || lifecycle.Currency == "" || len(lifecycle.Assessments) == 0 ||
		(lifecycle.LicenseType != IPLicenseRightToUse && lifecycle.LicenseType != IPLicenseRightToAccess) {
		return ErrIPLicenseLifecycleInvalid
	}
	first := lifecycle.Assessments[0].Input
	periods := make(map[string][2]time.Time)
	for i, assessment := range lifecycle.Assessments {
		input, result := assessment.Input, assessment.Result
		if validateIPLicensePeriod(input) != nil || input.ContractID != lifecycle.ContractID ||
			input.LicenseType != lifecycle.LicenseType || input.Currency != lifecycle.Currency ||
			!input.FixedFee.Equal(first.FixedFee) || !input.RoyaltyRate.Equal(first.RoyaltyRate) {
			return ErrIPLicenseLifecycleInvalid
		}
		if i > 0 && !dateOnly(input.AssessmentEffectiveDate).After(dateOnly(lifecycle.Assessments[i-1].Input.AssessmentEffectiveDate)) {
			return ErrIPLicenseLifecycleInvalid
		}
		expected, err := EvaluateIPLicense(input)
		if err != nil || !sameIPLicenseResult(result, expected) {
			return ErrIPLicenseLifecycleInvalid
		}
		periods[ipLicensePeriodKey(input)] = [2]time.Time{dateOnly(input.PeriodStart), dateOnly(input.PeriodEnd)}
		if lifecycle.Cancellation != nil && !dateOnly(input.AssessmentEffectiveDate).Before(dateOnly(lifecycle.Cancellation.EffectiveDate)) {
			return ErrIPLicenseLifecycleInvalid
		}
	}
	ordered := make([][2]time.Time, 0, len(periods))
	for _, period := range periods {
		ordered = append(ordered, period)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i][0].Before(ordered[j][0]) })
	for i := 1; i < len(ordered); i++ {
		if !ordered[i][0].After(ordered[i-1][1]) {
			return ErrIPLicensePeriodConflict
		}
	}
	if lifecycle.Cancellation != nil {
		cancellation := lifecycle.Cancellation
		lastDate := lifecycle.Assessments[len(lifecycle.Assessments)-1].Input.AssessmentEffectiveDate
		if cancellation.EffectiveDate.IsZero() || !dateOnly(cancellation.EffectiveDate).After(dateOnly(lastDate)) ||
			strings.TrimSpace(cancellation.Source) == "" || strings.TrimSpace(cancellation.EvidenceRef) == "" ||
			strings.TrimSpace(cancellation.Reason) == "" {
			return ErrIPLicenseLifecycleInvalid
		}
	}
	return nil
}

func validateIPLicensePeriod(input IPLicenseInput) error {
	if input.PeriodStart.IsZero() || input.PeriodEnd.IsZero() ||
		dateOnly(input.PeriodStart).After(dateOnly(input.PeriodEnd)) {
		return fmt.Errorf("%w: a valid assessment period is required", ErrIPLicenseLifecycleInvalid)
	}
	return nil
}

func validateIPLicensePeriodCompatibility(history []IPLicenseAssessmentRecord, input IPLicenseInput) error {
	key := ipLicensePeriodKey(input)
	periods := make(map[string][2]time.Time)
	for _, previous := range history {
		previousKey := ipLicensePeriodKey(previous.Input)
		if previousKey == key {
			continue
		}
		periods[previousKey] = [2]time.Time{dateOnly(previous.Input.PeriodStart), dateOnly(previous.Input.PeriodEnd)}
	}
	newPeriod := [2]time.Time{dateOnly(input.PeriodStart), dateOnly(input.PeriodEnd)}
	for _, previous := range periods {
		if !newPeriod[1].Before(previous[0]) && !newPeriod[0].After(previous[1]) {
			return ErrIPLicensePeriodConflict
		}
	}
	return nil
}

func (lifecycle IPLicenseLifecycle) totalRoyaltyByPeriod() decimal.Decimal {
	latest := make(map[string]decimal.Decimal)
	for _, assessment := range lifecycle.Assessments {
		latest[ipLicensePeriodKey(assessment.Input)] = assessment.Result.RoyaltyRevenue
	}
	total := decimal.Zero
	for _, amount := range latest {
		total = total.Add(amount)
	}
	return total
}

func ipLicensePeriodKey(input IPLicenseInput) string {
	return dateOnly(input.PeriodStart).Format(time.DateOnly) + "/" + dateOnly(input.PeriodEnd).Format(time.DateOnly)
}

func sameIPLicenseResult(left, right IPLicenseResult) bool {
	return left.LicenseType == right.LicenseType && left.FixedRevenue.Equal(right.FixedRevenue) &&
		left.RoyaltyRevenue.Equal(right.RoyaltyRevenue) && left.TotalRevenue.Equal(right.TotalRevenue) &&
		left.RecognitionPattern == right.RecognitionPattern && left.Currency == right.Currency &&
		left.AssessmentSource == right.AssessmentSource && left.AssessmentRef == right.AssessmentRef &&
		left.EffectiveDate.Equal(right.EffectiveDate) && left.RoyaltyRecognitionDate.Equal(right.RoyaltyRecognitionDate)
}

func cloneIPLicenseLifecycle(lifecycle IPLicenseLifecycle) IPLicenseLifecycle {
	lifecycle.Assessments = append([]IPLicenseAssessmentRecord(nil), lifecycle.Assessments...)
	if lifecycle.Cancellation != nil {
		cancellation := *lifecycle.Cancellation
		lifecycle.Cancellation = &cancellation
	}
	return lifecycle
}
