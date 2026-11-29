package ifrs15

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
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
	variableOnly.VariableEstimate = &VariableConsiderationEstimate{FinalAmount: testMoney(t, "1000", "USD")}
	if contract, err := NewAssessedContract(variableOnly); err != nil || !contract.TransactionPrice.Amount().Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("variable-only price = %+v, %v", contract, err)
	}

	variablePlusFixed := valid
	variablePlusFixed.HasVariableConsideration = true
	variablePlusFixed.VariableEstimate = &VariableConsiderationEstimate{FinalAmount: testMoney(t, "50", "USD")}
	if contract, err := NewAssessedContract(variablePlusFixed); err != nil || !contract.TransactionPrice.Amount().Equal(decimal.NewFromInt(1050)) {
		t.Fatalf("variable-plus-fixed price = %+v, %v", contract, err)
	}

	withFinancing := valid
	withFinancing.HasSignificantFinancing = true
	withFinancing.FinancingComponent = &FinancingComponent{TransactionPrice: testMoney(t, "900", "USD")}
	if contract, err := NewAssessedContract(withFinancing); err != nil || !contract.TransactionPrice.Amount().Equal(decimal.NewFromInt(900)) {
		t.Fatalf("financing price = %+v, %v", contract, err)
	}
}
