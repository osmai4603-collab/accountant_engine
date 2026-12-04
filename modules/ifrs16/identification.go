package ifrs16

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var ErrInvalidLeaseIdentification = errors.New("invalid host-evidenced lease identification")

type LeaseComponentType string

const (
	LeaseComponentLease    LeaseComponentType = "lease"
	LeaseComponentNonLease LeaseComponentType = "non_lease"
)

// LeaseIdentificationInput carries the host's conclusion on whether an
// arrangement contains a lease and the evidence for identifying each asset
// and its lease/non-lease components. It never decides the legal facts itself.
type LeaseIdentificationInput struct {
	ArrangementID                     uuid.UUID
	ContainsLease                     bool
	AssessmentSource                  string
	AssessmentReference               string
	AssessmentDate                    time.Time
	DecisionRationale                 string
	IdentifiedAssetEvidenceReference  string
	EconomicBenefitsEvidenceReference string
	DirectionOfUseEvidenceReference   string
	TotalConsideration                types.Money
	Components                        []LeaseComponentInput
}

type LeaseComponentInput struct {
	ID                          uuid.UUID
	Description                 string
	Type                        LeaseComponentType
	StandaloneSellingPrice      types.Money
	AssessmentEvidenceReference string
}

type LeaseComponentAllocation struct {
	ID                          uuid.UUID
	Description                 string
	Type                        LeaseComponentType
	StandaloneSellingPrice      types.Money
	AllocatedConsideration      types.Money
	AssessmentEvidenceReference string
}

type LeaseIdentificationResult struct {
	ArrangementID       uuid.UUID
	ContainsLease       bool
	AssessmentSource    string
	AssessmentReference string
	AssessmentDate      time.Time
	Components          []LeaseComponentAllocation
}

// EvaluateLeaseIdentification validates host evidence and allocates
// consideration by relative standalone selling prices across identified
// components. A no-lease conclusion requires evidence and returns no lease
// measurement components.
func EvaluateLeaseIdentification(input LeaseIdentificationInput) (LeaseIdentificationResult, error) {
	if input.ArrangementID == uuid.Nil || input.AssessmentDate.IsZero() ||
		strings.TrimSpace(input.AssessmentSource) == "" || strings.TrimSpace(input.AssessmentReference) == "" ||
		strings.TrimSpace(input.DecisionRationale) == "" ||
		strings.TrimSpace(input.IdentifiedAssetEvidenceReference) == "" ||
		strings.TrimSpace(input.EconomicBenefitsEvidenceReference) == "" ||
		strings.TrimSpace(input.DirectionOfUseEvidenceReference) == "" {
		return LeaseIdentificationResult{}, ErrInvalidLeaseIdentification
	}
	result := LeaseIdentificationResult{
		ArrangementID: input.ArrangementID, ContainsLease: input.ContainsLease,
		AssessmentSource:    strings.TrimSpace(input.AssessmentSource),
		AssessmentReference: strings.TrimSpace(input.AssessmentReference),
		AssessmentDate:      input.AssessmentDate.UTC(),
	}
	if !input.ContainsLease {
		if len(input.Components) != 0 || input.TotalConsideration.Currency() != "" {
			return LeaseIdentificationResult{}, fmt.Errorf("%w: no-lease decision cannot include lease measurement components", ErrInvalidLeaseIdentification)
		}
		return result, nil
	}
	if len(input.Components) == 0 || input.TotalConsideration.Currency() == "" ||
		!input.TotalConsideration.Amount().IsPositive() ||
		!input.TotalConsideration.Equal(input.TotalConsideration.RoundForPosting()) {
		return LeaseIdentificationResult{}, ErrInvalidLeaseIdentification
	}
	components := append([]LeaseComponentInput(nil), input.Components...)
	seen := make(map[uuid.UUID]struct{}, len(components))
	hasLeaseComponent := false
	standaloneTotal := decimal.Zero
	currency := input.TotalConsideration.Currency()
	for _, component := range components {
		if component.ID == uuid.Nil || strings.TrimSpace(component.Description) == "" ||
			strings.TrimSpace(component.AssessmentEvidenceReference) == "" ||
			(component.Type != LeaseComponentLease && component.Type != LeaseComponentNonLease) ||
			component.StandaloneSellingPrice.Currency() != currency ||
			!component.StandaloneSellingPrice.Amount().IsPositive() ||
			!component.StandaloneSellingPrice.Equal(component.StandaloneSellingPrice.RoundForPosting()) {
			return LeaseIdentificationResult{}, ErrInvalidLeaseIdentification
		}
		if _, exists := seen[component.ID]; exists {
			return LeaseIdentificationResult{}, fmt.Errorf("%w: duplicate component ID", ErrInvalidLeaseIdentification)
		}
		seen[component.ID] = struct{}{}
		hasLeaseComponent = hasLeaseComponent || component.Type == LeaseComponentLease
		standaloneTotal = standaloneTotal.Add(component.StandaloneSellingPrice.Amount())
	}
	if !hasLeaseComponent || !standaloneTotal.IsPositive() {
		return LeaseIdentificationResult{}, fmt.Errorf("%w: arrangement must identify at least one lease component", ErrInvalidLeaseIdentification)
	}
	allocations, err := allocateLeaseConsideration(input.TotalConsideration, components, standaloneTotal)
	if err != nil {
		return LeaseIdentificationResult{}, err
	}
	result.Components = make([]LeaseComponentAllocation, len(components))
	for i, component := range components {
		result.Components[i] = LeaseComponentAllocation{
			ID: component.ID, Description: component.Description, Type: component.Type,
			StandaloneSellingPrice:      component.StandaloneSellingPrice,
			AllocatedConsideration:      allocations[component.ID],
			AssessmentEvidenceReference: strings.TrimSpace(component.AssessmentEvidenceReference),
		}
	}
	return result, nil
}

type leaseAllocationRemainder struct {
	id        uuid.UUID
	component LeaseComponentInput
	remainder decimal.Decimal
	minor     decimal.Decimal
}

func allocateLeaseConsideration(
	consideration types.Money,
	components []LeaseComponentInput,
	standaloneTotal decimal.Decimal,
) (map[uuid.UUID]types.Money, error) {
	minorUnits := int32(types.CurrencyMinorUnit(consideration.Currency()))
	factor := decimal.New(1, minorUnits)
	totalMinor := consideration.Amount().Mul(factor).Round(0)
	baseTotal := decimal.Zero
	rows := make([]leaseAllocationRemainder, len(components))
	for i, component := range components {
		exactMinor := totalMinor.Mul(component.StandaloneSellingPrice.Amount()).Div(standaloneTotal)
		baseMinor := exactMinor.Floor()
		rows[i] = leaseAllocationRemainder{
			id: component.ID, component: component,
			remainder: exactMinor.Sub(baseMinor), minor: baseMinor,
		}
		baseTotal = baseTotal.Add(baseMinor)
	}
	remaining := totalMinor.Sub(baseTotal)
	if !remaining.IsInteger() || remaining.IsNegative() || !remaining.LessThan(decimal.NewFromInt(int64(len(rows)))) {
		return nil, ErrInvalidLeaseIdentification
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].remainder.Equal(rows[j].remainder) {
			return rows[i].id.String() < rows[j].id.String()
		}
		return rows[i].remainder.GreaterThan(rows[j].remainder)
	})
	for i := int64(0); i < remaining.IntPart(); i++ {
		rows[i].minor = rows[i].minor.Add(decimal.NewFromInt(1))
	}
	allocations := make(map[uuid.UUID]types.Money, len(rows))
	for _, row := range rows {
		amount, err := types.NewMoney(row.minor.Div(factor), consideration.Currency())
		if err != nil {
			return nil, err
		}
		allocations[row.id] = amount
	}
	return allocations, nil
}
