package ifrs15

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

// ControlTransferInput defines the host-supplied evidence for control transfer
// and progress measurement (IFRS 15.31-45).
type ControlTransferInput struct {
	ContractID         uuid.UUID
	ObligationID       uuid.UUID
	SatisfactionDate   time.Time
	ProgressPercentage decimal.Decimal // 0..100
	HostEvidenceRef    string
	MeasurementMethod  string // e.g., "output_milestone", "cost_to_cost"
}

func (c ControlTransferInput) Validate() error {
	if c.ContractID == uuid.Nil || c.ObligationID == uuid.Nil || c.SatisfactionDate.IsZero() {
		return errors.New("ifrs15: contract id, obligation id, and satisfaction date are required")
	}
	if strings.TrimSpace(c.HostEvidenceRef) == "" || strings.TrimSpace(c.MeasurementMethod) == "" {
		return errors.New("ifrs15: host evidence reference and measurement method are required")
	}
	if c.ProgressPercentage.IsNegative() || c.ProgressPercentage.GreaterThan(decimal.NewFromInt(100)) {
		return errors.New("ifrs15: progress percentage must be between 0 and 100")
	}
	return nil
}

type PrincipalAgentRole string

const (
	RolePrincipal PrincipalAgentRole = "principal"
	RoleAgent     PrincipalAgentRole = "agent"
)

// PrincipalAgentIndicatorEvidence records the host's conclusion and the
// evidence used for one IFRS 15.B37 indicator. Indicators are not a scoring
// model; the host documents the overall role determination separately.
type PrincipalAgentIndicatorEvidence struct {
	Applies           bool
	EvidenceReference string
}

type PrincipalAgentInput struct {
	ContractID                     uuid.UUID
	ControlsBeforeTransferEvidence PrincipalAgentIndicatorEvidence
	PrimaryResponsibilityEvidence  PrincipalAgentIndicatorEvidence
	InventoryRiskEvidence          PrincipalAgentIndicatorEvidence
	PricingDiscretionEvidence      PrincipalAgentIndicatorEvidence
	HostDeterminedRole             PrincipalAgentRole
	DeterminationRationale         string
	AssessmentSource               string
	AssessmentRef                  string
	AssessmentEffectiveDate        time.Time
	GrossConsideration             decimal.Decimal
	SupplierCost                   decimal.Decimal
	Currency                       string

	// Deprecated: retained for source compatibility. These flags are ignored;
	// new assessments must provide the evidence-bearing fields above.
	ControlsBeforeTrans bool
	PrimaryFulfillment  bool
	InventoryRisk       bool
	PricingDiscretion   bool
}

type PrincipalAgentResult struct {
	Role              PrincipalAgentRole
	RecognizedRevenue decimal.Decimal
	CommissionFee     decimal.Decimal
	Currency          string
	AssessmentSource  string
	AssessmentRef     string
	EffectiveDate     time.Time
}

// EvaluatePrincipalVsAgent validates the host's IFRS 15.B34-B38 role
// assessment and applies its gross or net presentation to the supplied amount.
func EvaluatePrincipalVsAgent(in PrincipalAgentInput) (PrincipalAgentResult, error) {
	if in.ContractID == uuid.Nil || strings.TrimSpace(in.Currency) == "" || strings.TrimSpace(in.AssessmentRef) == "" ||
		strings.TrimSpace(in.AssessmentSource) == "" || in.AssessmentEffectiveDate.IsZero() ||
		strings.TrimSpace(in.DeterminationRationale) == "" {
		return PrincipalAgentResult{}, errors.New("ifrs15: contract id, currency, dated assessment source/reference, and rationale are required")
	}
	for _, evidence := range []PrincipalAgentIndicatorEvidence{
		in.ControlsBeforeTransferEvidence, in.PrimaryResponsibilityEvidence,
		in.InventoryRiskEvidence, in.PricingDiscretionEvidence,
	} {
		if strings.TrimSpace(evidence.EvidenceReference) == "" {
			return PrincipalAgentResult{}, errors.New("ifrs15: evidence reference is required for each assessed principal-agent indicator")
		}
	}
	if in.HostDeterminedRole != RolePrincipal && in.HostDeterminedRole != RoleAgent {
		return PrincipalAgentResult{}, errors.New("ifrs15: host must determine principal or agent role")
	}
	if in.GrossConsideration.IsNegative() || in.SupplierCost.IsNegative() {
		return PrincipalAgentResult{}, errors.New("ifrs15: gross consideration and supplier cost must be non-negative")
	}
	netFee := in.GrossConsideration.Sub(in.SupplierCost)
	if in.HostDeterminedRole == RolePrincipal {
		return PrincipalAgentResult{
			Role:              RolePrincipal,
			RecognizedRevenue: in.GrossConsideration,
			CommissionFee:     netFee,
			Currency:          in.Currency,
			AssessmentSource:  in.AssessmentSource,
			AssessmentRef:     in.AssessmentRef,
			EffectiveDate:     in.AssessmentEffectiveDate,
		}, nil
	}
	return PrincipalAgentResult{
		Role:              RoleAgent,
		RecognizedRevenue: netFee,
		CommissionFee:     netFee,
		Currency:          in.Currency,
		AssessmentSource:  in.AssessmentSource,
		AssessmentRef:     in.AssessmentRef,
		EffectiveDate:     in.AssessmentEffectiveDate,
	}, nil
}

type IPLicenseType string

const (
	IPLicenseRightToAccess IPLicenseType = "right_to_access" // over time (IFRS 15.B58)
	IPLicenseRightToUse    IPLicenseType = "right_to_use"    // point in time (IFRS 15.B61)
)

type IPLicenseInput struct {
	ContractID                   uuid.UUID
	LicenseType                  IPLicenseType
	FixedFee                     decimal.Decimal
	SalesUsageBase               decimal.Decimal
	RoyaltyRate                  decimal.Decimal // e.g. 0.05 for 5%
	SalesOccurred                bool
	Currency                     string
	PeriodStart                  time.Time
	PeriodEnd                    time.Time
	AssessmentSource             string
	AssessmentRef                string
	AssessmentEffectiveDate      time.Time
	ProgressToDate               decimal.Decimal // 0..100 for a right-to-access license
	ProgressEvidenceReference    string
	PerformanceSatisfactionDate  time.Time // transfer date for right-to-use; service start for access
	PerformanceEvidenceReference string
	SalesDate                    time.Time
	SalesEvidenceReference       string
}

type IPLicenseResult struct {
	LicenseType            IPLicenseType
	FixedRevenue           decimal.Decimal
	RoyaltyRevenue         decimal.Decimal
	TotalRevenue           decimal.Decimal
	RecognitionPattern     string
	Currency               string
	AssessmentSource       string
	AssessmentRef          string
	EffectiveDate          time.Time
	RoyaltyRecognitionDate time.Time
}

// EvaluateIPLicense applies IFRS 15.B52-B63 for symbolic/functional IP licenses
// and the sales- or usage-based royalty constraint (IFRS 15.B63).
func EvaluateIPLicense(in IPLicenseInput) (IPLicenseResult, error) {
	if in.ContractID == uuid.Nil || strings.TrimSpace(in.Currency) == "" ||
		strings.TrimSpace(in.AssessmentSource) == "" || strings.TrimSpace(in.AssessmentRef) == "" ||
		in.AssessmentEffectiveDate.IsZero() {
		return IPLicenseResult{}, errors.New("ifrs15: contract, currency, and dated assessment source/reference are required")
	}
	if in.FixedFee.IsNegative() || in.SalesUsageBase.IsNegative() || in.RoyaltyRate.IsNegative() {
		return IPLicenseResult{}, errors.New("ifrs15: fee, sales base, and royalty rate must be non-negative")
	}
	if _, err := types.NewMoney(in.FixedFee, in.Currency); err != nil {
		return IPLicenseResult{}, errors.New("ifrs15: invalid fixed-fee currency or amount")
	}
	if _, err := types.NewMoney(in.SalesUsageBase, in.Currency); err != nil {
		return IPLicenseResult{}, errors.New("ifrs15: invalid sales-base currency or amount")
	}
	pattern := "point_in_time"
	switch in.LicenseType {
	case IPLicenseRightToAccess:
		pattern = "over_time"
		if in.ProgressToDate.IsNegative() || in.ProgressToDate.GreaterThan(decimal.NewFromInt(100)) ||
			strings.TrimSpace(in.ProgressEvidenceReference) == "" || in.PerformanceSatisfactionDate.IsZero() ||
			strings.TrimSpace(in.PerformanceEvidenceReference) == "" {
			return IPLicenseResult{}, errors.New("ifrs15: right-to-access license requires dated progress and performance evidence")
		}
		if in.ProgressToDate.IsPositive() && dateOnly(in.PerformanceSatisfactionDate).After(dateOnly(in.AssessmentEffectiveDate)) {
			return IPLicenseResult{}, errors.New("ifrs15: right-to-access progress date cannot be after the assessment date")
		}
	case IPLicenseRightToUse:
		pattern = "point_in_time"
		if !in.PerformanceSatisfactionDate.IsZero() && strings.TrimSpace(in.PerformanceEvidenceReference) == "" {
			return IPLicenseResult{}, errors.New("ifrs15: right-to-use satisfaction date requires performance evidence")
		}
	default:
		return IPLicenseResult{}, fmt.Errorf("ifrs15: unsupported IP license type %q", in.LicenseType)
	}
	fixedRevenue := decimal.Zero
	if in.LicenseType == IPLicenseRightToUse {
		if !in.PerformanceSatisfactionDate.IsZero() && !in.PerformanceSatisfactionDate.After(in.AssessmentEffectiveDate) {
			fixedRevenue = in.FixedFee
		}
	} else {
		fixedRevenue = in.FixedFee.Mul(in.ProgressToDate).Div(decimal.NewFromInt(100))
	}
	fixedRevenue = fixedRevenue.Round(int32(types.CurrencyMinorUnit(in.Currency)))
	royalty := decimal.Zero
	var royaltyRecognitionDate time.Time
	if in.SalesOccurred {
		if in.PeriodStart.IsZero() || in.PeriodEnd.IsZero() || dateOnly(in.PeriodStart).After(dateOnly(in.PeriodEnd)) ||
			in.SalesDate.IsZero() || dateOnly(in.SalesDate).Before(dateOnly(in.PeriodStart)) || dateOnly(in.SalesDate).After(dateOnly(in.PeriodEnd)) ||
			dateOnly(in.SalesDate).After(dateOnly(in.AssessmentEffectiveDate)) || strings.TrimSpace(in.SalesEvidenceReference) == "" {
			return IPLicenseResult{}, errors.New("ifrs15: sales-based royalty requires dated period evidence for a sale already occurred")
		}
		if !in.PerformanceSatisfactionDate.IsZero() && !in.PerformanceSatisfactionDate.After(in.AssessmentEffectiveDate) {
			royaltyRecognitionDate = in.SalesDate
			if dateOnly(in.PerformanceSatisfactionDate).After(dateOnly(royaltyRecognitionDate)) {
				royaltyRecognitionDate = in.PerformanceSatisfactionDate
			}
			if in.LicenseType == IPLicenseRightToUse || !in.ProgressToDate.IsZero() {
				royalty = in.SalesUsageBase.Mul(in.RoyaltyRate).Round(int32(types.CurrencyMinorUnit(in.Currency)))
			}
		}
	} else if !in.SalesUsageBase.IsZero() || !in.SalesDate.IsZero() || strings.TrimSpace(in.SalesEvidenceReference) != "" {
		return IPLicenseResult{}, errors.New("ifrs15: future or unoccurred sales cannot support current royalty recognition")
	}
	return IPLicenseResult{
		LicenseType:            in.LicenseType,
		FixedRevenue:           fixedRevenue,
		RoyaltyRevenue:         royalty,
		TotalRevenue:           fixedRevenue.Add(royalty),
		RecognitionPattern:     pattern,
		Currency:               in.Currency,
		AssessmentSource:       in.AssessmentSource,
		AssessmentRef:          in.AssessmentRef,
		EffectiveDate:          in.AssessmentEffectiveDate,
		RoyaltyRecognitionDate: royaltyRecognitionDate,
	}, nil
}

// WithStandardProfile configures the host's IFRS 15 edition, effective date, and jurisdiction.
func WithStandardProfile(cfg standards.StandardProfileConfig) Option {
	return func(m *Module) {
		m.profileConfig = cfg
	}
}
