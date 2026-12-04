package ifrs15

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func TestR2RecognizeObligationErrorBranches(t *testing.T) {
	var nilUnit *Unit
	if _, _, err := nilUnit.RecognizeObligation(uuid.New(), uuid.New(), testMoney(t, "1", "USD"), time.Now()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("nil unit = %v, want ErrInvalidContract", err)
	}

	contract := p2IFRS15Contract(t)
	obligation := contract.Obligations[0]
	unit := p2IFRS15Unit(t)
	if err := unit.AddContract(contract); err != nil {
		t.Fatal(err)
	}
	zero, err := types.Zero("USD")
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := unit.RecognizeObligation(uuid.New(), obligation.ID, testMoney(t, "1", "USD"), time.Now()); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("missing contract = %v, want ErrContractNotFound", err)
	}
	if _, _, err := unit.RecognizeObligation(contract.ID, uuid.New(), testMoney(t, "1", "USD"), time.Now()); !errors.Is(err, ErrObligationNotFound) {
		t.Fatalf("missing obligation = %v, want ErrObligationNotFound", err)
	}
	if _, _, err := unit.RecognizeObligation(contract.ID, obligation.ID, zero, time.Now()); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("zero amount = %v, want ErrInvalidAmount", err)
	}

	badConfig := &Unit{}
	badConfig.config = UnitConfig{
		JournalID: uuid.Nil, CashAccountID: uuid.New(), ReceivableAccountID: uuid.New(),
		ContractAssetAccountID: uuid.New(), ContractLiabilityAccount: uuid.New(), RevenueAccountID: uuid.New(),
	}
	badConfig.contracts = map[uuid.UUID]Contract{contract.ID: contract}
	badConfig.recognizedByPO = map[uuid.UUID]map[uuid.UUID]types.Money{contract.ID: {obligation.ID: zero}}
	if _, _, err := badConfig.RecognizeObligation(contract.ID, obligation.ID, testMoney(t, "1", "USD"), time.Now()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("bad journal config = %v, want ErrInvalidContract", err)
	}
}

func TestR2NewAssessedContractAdditionalBranches(t *testing.T) {
	first := testObligation("2026-01-01", "", PointInTime, "50")
	second := testObligation("2026-02-01", "", PointInTime, "50")
	valid := assessedTestInput(t, first, second)

	tests := []struct {
		name   string
		mutate func(*FiveStepAssessment)
	}{
		{name: "nil contract id", mutate: func(in *FiveStepAssessment) { in.ContractID = uuid.Nil }},
		{name: "nil customer id", mutate: func(in *FiveStepAssessment) { in.CustomerID = uuid.Nil }},
		{name: "not approved", mutate: func(in *FiveStepAssessment) { in.Approved = false }},
		{name: "no enforceable rights", mutate: func(in *FiveStepAssessment) { in.EnforceableRightsIdentified = false }},
		{name: "no payment terms", mutate: func(in *FiveStepAssessment) { in.PaymentTermsIdentified = false }},
		{name: "no commercial substance", mutate: func(in *FiveStepAssessment) { in.CommercialSubstance = false }},
		{name: "collectibility not probable", mutate: func(in *FiveStepAssessment) { in.CollectibilityProbable = false }},
		{name: "no price basis", mutate: func(in *FiveStepAssessment) { in.FixedTransactionPrice, in.HasVariableConsideration = false, false }},
		{name: "variable without estimate", mutate: func(in *FiveStepAssessment) { in.HasVariableConsideration = true }},
		{name: "financing without component", mutate: func(in *FiveStepAssessment) { in.HasSignificantFinancing = true }},
		{name: "obligation count mismatch", mutate: func(in *FiveStepAssessment) { in.DistinctObligationIDs = in.DistinctObligationIDs[:1] }},
		{name: "no obligations", mutate: func(in *FiveStepAssessment) { in.Obligations = nil }},
		{name: "duplicate distinct assessment", mutate: func(in *FiveStepAssessment) {
			in.DistinctObligationIDs = []uuid.UUID{first.ID, first.ID}
			in.Obligations = []PerformanceObligation{first, {ID: first.ID, Description: "dup"}}
		}},
		{name: "unassessed obligation", mutate: func(in *FiveStepAssessment) {
			in.DistinctObligationIDs = []uuid.UUID{first.ID, uuid.New()}
		}},
		{name: "extra distinct assessment", mutate: func(in *FiveStepAssessment) {
			in.DistinctObligationIDs = append(in.DistinctObligationIDs, uuid.New())
			in.Obligations = append(in.Obligations, PerformanceObligation{ID: uuid.New(), Description: "extra"})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := valid
			test.mutate(&input)
			if _, err := NewAssessedContract(input); err == nil {
				t.Fatal("NewAssessedContract error = nil, want error")
			}
		})
	}

	variableOnly := valid
	variableOnly.FixedTransactionPrice = false
	variableOnly.HasVariableConsideration = true
	variableOnlyEstimate, err := EstimateVariableConsideration(
		MostLikelyAmount,
		[]ConsiderationOutcome{{Amount: testMoney(t, "1000", "USD"), Probability: decimal.NewFromInt(1)}},
		false, testMoney(t, "0", "USD"), "", time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("variable-only estimate: %v", err)
	}
	variableOnly.VariableEstimate = &variableOnlyEstimate
	if contract, err := NewAssessedContract(variableOnly); err != nil || !contract.TransactionPrice.Amount().Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("variable-only price = %+v, %v", contract, err)
	}

	variablePlusFixed := valid
	variablePlusFixed.HasVariableConsideration = true
	variablePlusFixedEstimate, err := EstimateVariableConsideration(
		MostLikelyAmount,
		[]ConsiderationOutcome{{Amount: testMoney(t, "50", "USD"), Probability: decimal.NewFromInt(1)}},
		false, testMoney(t, "0", "USD"), "", time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("variable-plus-fixed estimate: %v", err)
	}
	variablePlusFixed.VariableEstimate = &variablePlusFixedEstimate
	if contract, err := NewAssessedContract(variablePlusFixed); err != nil || !contract.TransactionPrice.Amount().Equal(decimal.NewFromInt(1050)) {
		t.Fatalf("variable-plus-fixed price = %+v, %v", contract, err)
	}
	variableContract, err := NewAssessedContract(variablePlusFixed)
	if err != nil {
		t.Fatalf("variable contract with evidence = %v", err)
	}
	store := NewInMemoryContractStore()
	companyID := uuid.New()
	if err := store.SaveContract(context.Background(), companyID, variableContract); err != nil {
		t.Fatalf("save variable contract: %v", err)
	}
	recovered, err := store.GetContract(context.Background(), companyID, variableContract.ID)
	if err != nil || len(recovered.VariableConsiderationHistory) != 1 ||
		recovered.VariableConsiderationHistory[0].Source != variablePlusFixed.AssessmentSource {
		t.Fatalf("stored variable estimate history = %+v, %v", recovered.VariableConsiderationHistory, err)
	}
	recovered.VariableConsiderationHistory[0].Outcomes[0].Amount = testMoney(t, "999", "USD")
	reloaded, err := store.GetContract(context.Background(), companyID, variableContract.ID)
	if err != nil || !reloaded.VariableConsiderationHistory[0].Outcomes[0].Amount.Amount().Equal(decimal.NewFromInt(50)) {
		t.Fatalf("caller mutation changed stored variable history: %+v, %v", reloaded.VariableConsiderationHistory, err)
	}
	variableAndFinancing := variablePlusFixed
	variableAndFinancing.HasSignificantFinancing = true
	if _, err := NewAssessedContract(variableAndFinancing); !errors.Is(err, ErrVariableFinancingCombinationUnsupported) {
		t.Fatalf("combined variable consideration and financing = %v", err)
	}

	withFinancing := valid
	withFinancing.HasSignificantFinancing = true
	financingComponent, err := CalculateFinancingComponent(
		withFinancing.ContractID, testMoney(t, "1000", "USD"), decimal.RequireFromString("0.10"),
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), EntityFinancing,
	)
	if err != nil {
		t.Fatalf("financing component fixture: %v", err)
	}
	financingComponent.RateSource = "host-market-rate-source"
	financingComponent.RateEvidenceReference = "RATE-2026-01"
	withFinancing.FinancingComponent = &financingComponent
	if contract, err := NewAssessedContract(withFinancing); err != nil ||
		!contract.TransactionPrice.Equal(financingComponent.TransactionPrice) ||
		contract.InitialFinancingComponent == nil || contract.InitialFinancingComponent.RateEvidenceReference != "RATE-2026-01" {
		t.Fatalf("financing price and provenance = %+v, %v", contract, err)
	}
}
