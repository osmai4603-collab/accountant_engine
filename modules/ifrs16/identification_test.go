package ifrs16

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func leaseIdentificationEvidence() LeaseIdentificationInput {
	return LeaseIdentificationInput{
		ArrangementID: uuid.New(), ContainsLease: true,
		AssessmentSource: "host legal and accounting review", AssessmentReference: "arrangement-review-42",
		AssessmentDate:                    time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
		DecisionRationale:                 "The contract grants control over use of an identified asset.",
		IdentifiedAssetEvidenceReference:  "asset-schedule-42",
		EconomicBenefitsEvidenceReference: "benefits-analysis-42",
		DirectionOfUseEvidenceReference:   "use-rights-analysis-42",
		TotalConsideration:                moneyForIdentification("1200", "USD"),
	}
}

func moneyForIdentification(amount, currency string) types.Money {
	money, err := types.NewMoneyFromString(amount, currency)
	if err != nil {
		panic(err)
	}
	return money
}

func TestEvaluateLeaseIdentificationSeparatesComponentsAndBalancesAllocation(t *testing.T) {
	input := leaseIdentificationEvidence()
	leaseID, serviceID := uuid.New(), uuid.New()
	input.Components = []LeaseComponentInput{
		{ID: leaseID, Description: "Office space", Type: LeaseComponentLease,
			StandaloneSellingPrice: moneyForIdentification("1000", "USD"), AssessmentEvidenceReference: "lease-component-1"},
		{ID: serviceID, Description: "Cleaning service", Type: LeaseComponentNonLease,
			StandaloneSellingPrice: moneyForIdentification("200", "USD"), AssessmentEvidenceReference: "service-component-1"},
	}
	result, err := EvaluateLeaseIdentification(input)
	if err != nil {
		t.Fatal(err)
	}
	if !result.ContainsLease || len(result.Components) != 2 {
		t.Fatalf("lease identification result = %+v", result)
	}
	allocatedTotal := decimal.Zero
	for _, component := range result.Components {
		allocatedTotal = allocatedTotal.Add(component.AllocatedConsideration.Amount())
		if component.ID == leaseID && !component.AllocatedConsideration.Equal(moneyForIdentification("1000", "USD")) {
			t.Fatalf("lease allocation = %s", component.AllocatedConsideration)
		}
		if component.ID == serviceID && !component.AllocatedConsideration.Equal(moneyForIdentification("200", "USD")) {
			t.Fatalf("service allocation = %s", component.AllocatedConsideration)
		}
	}
	if !allocatedTotal.Equal(input.TotalConsideration.Amount()) {
		t.Fatalf("component allocations total = %s, consideration = %s", allocatedTotal, input.TotalConsideration.Amount())
	}
}

func TestEvaluateLeaseIdentificationRoundsRemainderDeterministically(t *testing.T) {
	input := leaseIdentificationEvidence()
	input.TotalConsideration = moneyForIdentification("101", "JPY")
	firstID, secondID := uuid.MustParse("00000000-0000-0000-0000-000000000001"), uuid.MustParse("00000000-0000-0000-0000-000000000002")
	input.Components = []LeaseComponentInput{
		{ID: secondID, Description: "Service", Type: LeaseComponentNonLease,
			StandaloneSellingPrice: moneyForIdentification("1", "JPY"), AssessmentEvidenceReference: "service"},
		{ID: firstID, Description: "Asset use", Type: LeaseComponentLease,
			StandaloneSellingPrice: moneyForIdentification("1", "JPY"), AssessmentEvidenceReference: "lease"},
	}
	result, err := EvaluateLeaseIdentification(input)
	if err != nil {
		t.Fatal(err)
	}
	allocationsByID := make(map[uuid.UUID]types.Money, len(result.Components))
	for _, component := range result.Components {
		allocationsByID[component.ID] = component.AllocatedConsideration
	}
	if !allocationsByID[firstID].Equal(moneyForIdentification("51", "JPY")) ||
		!allocationsByID[secondID].Equal(moneyForIdentification("50", "JPY")) {
		t.Fatalf("deterministic allocation = %+v", result.Components)
	}
}

func TestEvaluateLeaseIdentificationRequiresHostEvidenceAndConsistentDecision(t *testing.T) {
	input := leaseIdentificationEvidence()
	input.ContainsLease = false
	input.TotalConsideration = types.Money{}
	result, err := EvaluateLeaseIdentification(input)
	if err != nil || result.ContainsLease || len(result.Components) != 0 {
		t.Fatalf("evidenced service-only decision = %+v, %v", result, err)
	}

	input = leaseIdentificationEvidence()
	input.EconomicBenefitsEvidenceReference = " "
	if _, err := EvaluateLeaseIdentification(input); !errors.Is(err, ErrInvalidLeaseIdentification) {
		t.Fatalf("missing control evidence error = %v", err)
	}

	input = leaseIdentificationEvidence()
	input.Components = []LeaseComponentInput{{
		ID: uuid.New(), Description: "Cleaning service", Type: LeaseComponentNonLease,
		StandaloneSellingPrice: moneyForIdentification("1200", "USD"), AssessmentEvidenceReference: "service-only",
	}}
	if _, err := EvaluateLeaseIdentification(input); !errors.Is(err, ErrInvalidLeaseIdentification) {
		t.Fatalf("lease decision without a lease component error = %v", err)
	}
}
