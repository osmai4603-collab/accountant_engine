package ifrs15

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func TestR2BuildDailyRecognitionSchedule(t *testing.T) {
	obligation := testObligation("2026-01-01", "2026-01-03", OverTime, "3")
	contract := testContract(t, "3", obligation)
	entries, err := BuildDailyRecognitionSchedule(contract, obligation)
	if err != nil {
		t.Fatalf("daily schedule = %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("daily schedule entries = %d, want 3", len(entries))
	}
	total := decimal.Zero
	for i, entry := range entries {
		if entry.ContractID != contract.ID || entry.PerformanceObligationID != obligation.ID ||
			entry.Status != SchedulePending ||
			!entry.RecognitionDate.Equal(time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("daily entry %d = %+v", i, entry)
		}
		if !entry.AmountToRecognize.Amount().Equal(decimal.NewFromInt(1)) {
			t.Fatalf("daily entry %d amount = %s, want 1", i, entry.AmountToRecognize.Amount())
		}
		total = total.Add(entry.AmountToRecognize.Amount())
	}
	if !total.Equal(decimal.NewFromInt(3)) {
		t.Fatalf("daily schedule total = %s, want 3", total)
	}

	point := testObligation("2026-02-01", "", PointInTime, "7")
	pointContract := testContract(t, "7", point)
	pointEntries, err := BuildDailyRecognitionSchedule(pointContract, point)
	if err != nil || len(pointEntries) != 1 ||
		!pointEntries[0].AmountToRecognize.Amount().Equal(decimal.NewFromInt(7)) ||
		!pointEntries[0].RecognitionDate.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("point-in-time schedule = %+v, %v", pointEntries, err)
	}

	unknown := testObligation("2026-01-01", "2026-01-03", OverTime, "3")
	if _, err := BuildDailyRecognitionSchedule(contract, unknown); !errors.Is(err, ErrObligationNotFound) {
		t.Fatalf("unknown obligation = %v, want ErrObligationNotFound", err)
	}
	if _, err := BuildDailyRecognitionSchedule(Contract{}, obligation); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("invalid contract = %v, want ErrInvalidContract", err)
	}

	reversed := obligation
	reversed.StartDate = time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	reversed.EndDate = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := contract.dailySchedule(reversed, contract.AllocatedPrices[obligation.ID]); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("reversed daily period = %v, want ErrInvalidPeriod", err)
	}
	if _, err := contract.monthlySchedule(reversed, contract.AllocatedPrices[obligation.ID]); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("reversed monthly period = %v, want ErrInvalidPeriod", err)
	}
}

func TestR2IFRS15ModificationRejectsInvalidInputs(t *testing.T) {
	obligation := testObligation("2026-01-01", "2026-12-31", OverTime, "100")
	contract := testContract(t, "100", obligation)
	date := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	price := func(value string) types.Money { return testMoney(t, value, "USD") }

	if _, _, err := ApplySeparateContractModification(Contract{}, ContractModification{}, uuid.New()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("separate contract with invalid existing contract = %v", err)
	}
	baseSeparate := ContractModification{
		ID: uuid.New(), ContractID: contract.ID, Type: ModificationSeparateContract, Date: date,
		Description: "approved addition", AssessmentSource: "signed change order", EvidenceReference: "co-1001",
		AdditionalPrice: price("10"),
	}
	missingID := baseSeparate
	missingID.ID = uuid.Nil
	if _, _, err := ApplySeparateContractModification(contract, missingID, uuid.New()); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("separate contract without ID = %v", err)
	}
	missingEvidence := baseSeparate
	missingEvidence.EvidenceReference = ""
	if _, _, err := ApplySeparateContractModification(contract, missingEvidence, uuid.New()); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("separate contract without evidence reference = %v", err)
	}
	wrongContract := baseSeparate
	wrongContract.ContractID = uuid.New()
	if _, _, err := ApplySeparateContractModification(contract, wrongContract, uuid.New()); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("separate contract with mismatched contract ID = %v", err)
	}
	wrongType := baseSeparate
	wrongType.Type = ModificationProspective
	if _, _, err := ApplySeparateContractModification(contract, wrongType, uuid.New()); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("separate contract with wrong type = %v", err)
	}
	if _, _, err := ApplySeparateContractModification(contract, baseSeparate, uuid.New()); !errors.Is(err, ErrInvalidObligation) {
		t.Fatalf("separate contract without added obligations = %v", err)
	}
	noPrice := baseSeparate
	noPrice.AdditionalPrice = testMoney(t, "10", "EUR")
	noPrice.AdditionalObligations = []PerformanceObligation{testObligation("2026-07-01", "", PointInTime, "10")}
	if _, _, err := ApplySeparateContractModification(contract, noPrice, uuid.New()); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("separate contract currency mismatch = %v", err)
	}

	baseProspective := ContractModification{
		ID: uuid.New(), ContractID: contract.ID, Type: ModificationProspective, Date: date,
		Description: "approved addition", AssessmentSource: "signed change order", EvidenceReference: "co-1002",
		AdditionalPrice: price("10"),
	}
	if _, err := ApplyProspectiveModification(Contract{}, baseProspective); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("prospective with invalid contract = %v", err)
	}
	missingID = baseProspective
	missingID.ID = uuid.Nil
	if _, err := ApplyProspectiveModification(contract, missingID); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("prospective without ID = %v", err)
	}
	wrongType = baseProspective
	wrongType.Type = ModificationCumulativeCatchUp
	if _, err := ApplyProspectiveModification(contract, wrongType); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("prospective with wrong type = %v", err)
	}
	badCurrency := baseProspective
	badCurrency.AdditionalPrice = testMoney(t, "10", "EUR")
	if _, err := ApplyProspectiveModification(contract, badCurrency); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("prospective currency mismatch = %v", err)
	}
	negativePrice := baseProspective
	negativePrice.AdditionalPrice, _ = types.NewMoney(decimal.NewFromInt(-10), "USD")
	if _, err := ApplyProspectiveModification(contract, negativePrice); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("prospective negative price = %v", err)
	}
	fullyRecognized, err := contract.ApplyRecognition(price("100"))
	if err != nil {
		t.Fatal(err)
	}
	fullyRecognized.RecognizedPrices[obligation.ID] = price("100")
	zeroRemaining := baseProspective
	zeroRemaining.AdditionalPrice = price("0")
	if _, err := ApplyProspectiveModification(fullyRecognized, zeroRemaining); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("prospective with no remaining consideration = %v", err)
	}
	noRemainingObligations := baseProspective
	if _, err := ApplyProspectiveModification(fullyRecognized, noRemainingObligations); !errors.Is(err, ErrInvalidObligation) {
		t.Fatalf("prospective with no remaining obligations = %v", err)
	}
	badAddedObligation := baseProspective
	badAddedObligation.AdditionalObligations = []PerformanceObligation{{
		ID: uuid.New(), Description: "added", StandalonePrice: testMoney(t, "10", "EUR"),
		RecognitionPattern: PointInTime, StartDate: date,
	}}
	if _, err := ApplyProspectiveModification(contract, badAddedObligation); !errors.Is(err, ErrInvalidObligation) {
		t.Fatalf("prospective with invalid added obligation = %v", err)
	}
}

func TestR2IFRS15CumulativeCatchUpBranches(t *testing.T) {
	obligation := testObligation("2026-01-01", "2026-12-31", OverTime, "100")
	contract := testContract(t, "100", obligation)
	date := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	progress := decimal.RequireFromString("0.2")
	base := ContractModification{
		ID: uuid.New(), ContractID: contract.ID, Type: ModificationCumulativeCatchUp, Date: date,
		Description: "approved scope update", AssessmentSource: "project assessment", EvidenceReference: "pa-1003",
		AdditionalPrice: testMoney(t, "10", "USD"), UpdatedProgress: &progress,
	}
	accounts := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}

	if _, _, err := ApplyCumulativeCatchUpModification(Contract{}, base, accounts[0], accounts[1], accounts[2], accounts[3]); err == nil {
		t.Fatal("expected invalid contract error for catch-up")
	}
	missingID := base
	missingID.ID = uuid.Nil
	if _, _, err := ApplyCumulativeCatchUpModification(contract, missingID, accounts[0], accounts[1], accounts[2], accounts[3]); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("catch-up without ID = %v", err)
	}
	wrongType := base
	wrongType.Type = ModificationProspective
	if _, _, err := ApplyCumulativeCatchUpModification(contract, wrongType, accounts[0], accounts[1], accounts[2], accounts[3]); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("catch-up with wrong type = %v", err)
	}
	highProgress := decimal.RequireFromString("1.1")
	badProgress := base
	badProgress.UpdatedProgress = &highProgress
	if _, _, err := ApplyCumulativeCatchUpModification(contract, badProgress, accounts[0], accounts[1], accounts[2], accounts[3]); !errors.Is(err, ErrInvalidModification) {
		t.Fatalf("catch-up with out-of-range progress = %v", err)
	}
	badCurrency := base
	badCurrency.AdditionalPrice = testMoney(t, "10", "EUR")
	if _, _, err := ApplyCumulativeCatchUpModification(contract, badCurrency, accounts[0], accounts[1], accounts[2], accounts[3]); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("catch-up currency mismatch = %v", err)
	}
	nonPositivePrice := base
	nonPositivePrice.AdditionalPrice, _ = types.NewMoney(decimal.NewFromInt(-100), "USD")
	if _, _, err := ApplyCumulativeCatchUpModification(contract, nonPositivePrice, accounts[0], accounts[1], accounts[2], accounts[3]); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("catch-up with non-positive price = %v", err)
	}

	recognized, err := contract.ApplyRecognition(testMoney(t, "60", "USD"))
	if err != nil {
		t.Fatal(err)
	}
	updated, entry, err := ApplyCumulativeCatchUpModification(recognized, base, uuid.New(), uuid.New(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("negative catch-up = %v", err)
	}
	if !updated.RecognizedAmount.Amount().Equal(decimal.NewFromInt(22)) {
		t.Fatalf("catch-up recognized amount = %s, want 22", updated.RecognizedAmount.Amount())
	}
	assertBalanced(t, entry)
	if len(entry.Lines) != 2 || entry.Lines[0].FunctionalDebit.Amount().StringFixed(2) != "38.00" ||
		entry.Lines[1].FunctionalCredit.Amount().StringFixed(2) != "38.00" {
		t.Fatalf("negative catch-up entry = %+v", entry.Lines)
	}
}

func TestR2IFRS15FinancingBranches(t *testing.T) {
	nominal := testMoney(t, "1000.00", "USD")
	transfer := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	payment := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	rate := decimal.RequireFromString("0.1")

	if _, err := CalculateFinancingComponent(uuid.Nil, nominal, rate, transfer, payment, CustomerFinancing); !errors.Is(err, ErrInvalidFinancingComponent) {
		t.Fatalf("nil contract ID = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), testMoney(t, "0", "USD"), rate, transfer, payment, CustomerFinancing); !errors.Is(err, ErrInvalidFinancingComponent) {
		t.Fatalf("zero nominal amount = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), nominal, rate, time.Time{}, payment, CustomerFinancing); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("missing transfer date = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), nominal, rate, transfer, payment, FinancingType("other")); !errors.Is(err, ErrInvalidFinancingComponent) {
		t.Fatalf("unknown financing type = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), nominal, rate, transfer, transfer.AddDate(0, 0, 1), CustomerFinancing); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("customer financing with late payment = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), nominal, rate, transfer, payment, EntityFinancing); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("entity financing with early payment = %v", err)
	}
	if _, err := CalculateFinancingComponent(uuid.New(), nominal, decimal.Zero, transfer, payment, CustomerFinancing); !errors.Is(err, ErrInvalidDiscountRate) {
		t.Fatalf("multi-year financing with zero rate = %v", err)
	}

	zeroRate := decimal.Zero
	short, err := CalculateFinancingComponent(uuid.New(), nominal, zeroRate, transfer, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), CustomerFinancing)
	if err != nil || !short.PracticalExpedient || len(short.Schedule) != 0 {
		t.Fatalf("practical expedient = %+v, %v", short, err)
	}
	customer, err := CalculateFinancingComponent(uuid.New(), nominal, rate, transfer, payment, CustomerFinancing)
	if err != nil || len(customer.Schedule) < 3 {
		t.Fatalf("customer multi-year schedule = %+v, %v", customer, err)
	}
	entity, err := CalculateFinancingComponent(uuid.New(), nominal, rate, payment, transfer, EntityFinancing)
	if err != nil || len(entity.Schedule) < 3 {
		t.Fatalf("entity multi-year schedule = %+v, %v", entity, err)
	}
	if _, err := BuildFinancingInterestJournal(FinancingComponent{}, customer.Schedule[0], uuid.Nil,
		transfer, uuid.New(), uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("financing journal without journal ID = %v", err)
	}
	if _, err := BuildFinancingInterestJournal(customer, customer.Schedule[0], uuid.New(), transfer,
		uuid.Nil, uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("financing journal without interest account = %v", err)
	}
	if _, err := BuildFinancingInterestJournal(customer, customer.Schedule[0], uuid.New(), time.Time{},
		uuid.New(), uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("financing journal without date = %v", err)
	}
	zeroPeriod := customer.Schedule[0]
	zeroPeriod.InterestAmount = testMoney(t, "0", "USD")
	if _, err := BuildFinancingInterestJournal(customer, zeroPeriod, uuid.New(), transfer,
		uuid.New(), uuid.New(), uuid.New()); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("financing journal without interest = %v", err)
	}
	customerEntry, err := BuildFinancingInterestJournal(customer, customer.Schedule[0], uuid.New(), transfer,
		uuid.New(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	assertBalanced(t, customerEntry)
	entityEntry, err := BuildFinancingInterestJournal(entity, entity.Schedule[0], uuid.New(), payment,
		uuid.New(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	assertBalanced(t, entityEntry)
}

func TestR2IFRS15AssessmentAndWorkflowErrors(t *testing.T) {
	obligation := testObligation("2026-01-01", "", PointInTime, "100")
	valid := assessedTestInput(t, obligation)
	if _, err := NewAssessedContract(FiveStepAssessment{}); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("empty assessment = %v", err)
	}
	noPriceType := valid
	noPriceType.FixedTransactionPrice = false
	if _, err := NewAssessedContract(noPriceType); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("assessment without price basis = %v", err)
	}
	missingVariable := noPriceType
	missingVariable.HasVariableConsideration = true
	if _, err := NewAssessedContract(missingVariable); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("variable assessment without estimate = %v", err)
	}
	missingFinancing := valid
	missingFinancing.HasSignificantFinancing = true
	if _, err := NewAssessedContract(missingFinancing); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("financing assessment without component = %v", err)
	}
	countMismatch := valid
	countMismatch.DistinctObligationIDs = nil
	if _, err := NewAssessedContract(countMismatch); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("distinct-obligation count mismatch = %v", err)
	}
	nilDistinct := valid
	nilDistinct.DistinctObligationIDs = []uuid.UUID{uuid.Nil}
	if _, err := NewAssessedContract(nilDistinct); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("nil distinct-obligation ID = %v", err)
	}
	duplicateDistinct := valid
	duplicateDistinct.DistinctObligationIDs = []uuid.UUID{obligation.ID, obligation.ID}
	if _, err := NewAssessedContract(duplicateDistinct); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("duplicate distinct-obligation ID = %v", err)
	}
	unassessed := valid
	unassessed.DistinctObligationIDs = []uuid.UUID{uuid.New()}
	if _, err := NewAssessedContract(unassessed); !errors.Is(err, ErrRevenueAssessmentRequired) {
		t.Fatalf("unassessed obligation = %v", err)
	}

	var nilWorkflow *RevenueWorkflow
	if _, err := nilWorkflow.AddContract(valid); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("nil workflow AddContract = %v", err)
	}
	if _, _, err := nilWorkflow.Recognize(context.Background(), uuid.New(), SatisfactionEvent{}); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("nil workflow Recognize = %v", err)
	}

	workflow, err := NewRevenueWorkflow(testMapping(), &testRevenueApplication{})
	if err != nil {
		t.Fatal(err)
	}
	amount := testMoney(t, "100", "USD")
	event := SatisfactionEvent{
		ID: uuid.New(), ObligationID: obligation.ID, Amount: amount,
		Date: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		Evidence: ServiceDeliveryEvidence{
			Satisfied: true, MeasureBasis: "output", Source: "host-delivery-system", EvidenceReference: "R2-DELIVERY-01",
		},
	}
	if _, _, err := workflow.Recognize(context.Background(), uuid.New(), event); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("missing workflow contract = %v", err)
	}
	if _, err := workflow.AddContract(valid); err != nil {
		t.Fatal(err)
	}
	if _, err := workflow.AddContract(valid); !errors.Is(err, ErrInvalidContract) {
		t.Fatalf("duplicate workflow contract = %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := workflow.Recognize(canceled, valid.ContractID, event); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled workflow Recognize = %v", err)
	}
	noEvidence := event
	noEvidence.Evidence.Satisfied = false
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, noEvidence); !errors.Is(err, ErrRevenueEvidenceRequired) {
		t.Fatalf("missing evidence = %v", err)
	}
	unknownObligation := event
	unknownObligation.ObligationID = uuid.New()
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, unknownObligation); !errors.Is(err, ErrObligationNotFound) {
		t.Fatalf("unknown obligation = %v", err)
	}
	wrongCurrency := event
	wrongCurrency.Amount = testMoney(t, "100", "EUR")
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, wrongCurrency); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("wrong currency = %v", err)
	}
	exceeded := event
	exceeded.Amount = testMoney(t, "1001", "USD")
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, exceeded); !errors.Is(err, ErrRecognitionExceeded) {
		t.Fatalf("recognition above allocation = %v", err)
	}
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, event); err != nil {
		t.Fatalf("first workflow recognition = %v", err)
	}
	conflicting := event
	conflicting.Amount = testMoney(t, "1", "USD")
	if _, _, err := workflow.Recognize(context.Background(), valid.ContractID, conflicting); !errors.Is(err, ErrRevenueEventConflict) {
		t.Fatalf("reused event ID = %v", err)
	}
}
