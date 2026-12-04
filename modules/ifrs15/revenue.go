package ifrs15

import (
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidContract     = errors.New("invalid revenue contract")
	ErrInvalidObligation   = errors.New("invalid performance obligation")
	ErrInvalidAmount       = errors.New("invalid revenue amount")
	ErrInvalidPeriod       = errors.New("invalid recognition period")
	ErrObligationNotFound  = errors.New("performance obligation not found")
	ErrRecognitionExceeded = errors.New("recognized revenue exceeds transaction price")
)

type RecognitionPattern string

const (
	PointInTime RecognitionPattern = "point_in_time"
	OverTime    RecognitionPattern = "over_time"
)

type ScheduleStatus string

const (
	SchedulePending    ScheduleStatus = "pending"
	ScheduleRecognized ScheduleStatus = "recognized"
	ScheduleDeferred   ScheduleStatus = "deferred"
)

type ScheduleFrequency string

const (
	Daily   ScheduleFrequency = "daily"
	Monthly ScheduleFrequency = "monthly"
)

type PerformanceObligation struct {
	ID                 uuid.UUID
	Description        string
	StandalonePrice    types.Money
	RecognitionPattern RecognitionPattern
	StartDate          time.Time
	EndDate            time.Time
}

// ContractAssessmentProvenance identifies the host evidence used to approve
// the contract assessment. The module records the reference; it does not
// replace the host's legal or accounting judgment.
type ContractAssessmentProvenance struct {
	Source            string    `json:"source"`
	EvidenceReference string    `json:"evidence_reference"`
	EffectiveDate     time.Time `json:"effective_date"`
}

type Contract struct {
	ID                           uuid.UUID                       `json:"id"`
	CustomerID                   uuid.UUID                       `json:"customer_id"`
	Currency                     string                          `json:"currency"`
	TransactionPrice             types.Money                     `json:"transaction_price"`
	Obligations                  []PerformanceObligation         `json:"obligations"`
	AllocatedPrices              map[uuid.UUID]types.Money       `json:"allocated_prices"`
	BilledAmount                 types.Money                     `json:"billed_amount"`
	RecognizedAmount             types.Money                     `json:"recognized_amount"`
	Status                       ContractStatus                  `json:"status,omitempty"`
	RecognizedPrices             map[uuid.UUID]types.Money       `json:"recognized_prices,omitempty"`
	Assessment                   *ContractAssessmentProvenance   `json:"assessment,omitempty"`
	VariableConsiderationHistory []VariableConsiderationEstimate `json:"variable_consideration_history,omitempty"`
	InitialFinancingComponent    *FinancingComponent             `json:"initial_financing_component,omitempty"`
	ModificationHistory          []ContractModificationRecord    `json:"modification_history,omitempty"`
	RecognitionEventHistory      []RecognitionEventRecord        `json:"recognition_event_history,omitempty"`
}

// RecognitionEventRecord is the durable idempotency receipt for a posted
// satisfaction event. A restarted workflow can return a replay without
// recognizing or posting the event again.
type RecognitionEventRecord struct {
	EventID     uuid.UUID            `json:"event_id"`
	PayloadHash string               `json:"payload_hash"`
	Entry       journal.JournalEntry `json:"entry"`
}

type RevenueScheduleEntry struct {
	ContractID              uuid.UUID
	PerformanceObligationID uuid.UUID
	RecognitionDate         time.Time
	AmountToRecognize       types.Money
	Status                  ScheduleStatus
}

// NewContract validates the five-step inputs and allocates transaction price
// using the relative standalone selling prices of its obligations.
func NewContract(id, customerID uuid.UUID, transactionPrice types.Money, obligations []PerformanceObligation) (Contract, error) {
	if id == uuid.Nil || customerID == uuid.Nil || transactionPrice.Currency() == "" || !transactionPrice.Amount().IsPositive() {
		return Contract{}, ErrInvalidContract
	}
	var err error
	transactionPrice, err = transactionPrice.Rounded()
	if err != nil || !transactionPrice.Amount().IsPositive() {
		return Contract{}, ErrInvalidAmount
	}
	if len(obligations) == 0 {
		return Contract{}, ErrInvalidObligation
	}
	currency := transactionPrice.Currency()
	seen := make(map[uuid.UUID]struct{}, len(obligations))
	standaloneTotal := decimal.Zero
	for _, obligation := range obligations {
		if obligation.ID == uuid.Nil || obligation.Description == "" {
			return Contract{}, ErrInvalidObligation
		}
		if _, exists := seen[obligation.ID]; exists {
			return Contract{}, fmt.Errorf("%w: duplicate obligation ID", ErrInvalidObligation)
		}
		seen[obligation.ID] = struct{}{}
		if obligation.StandalonePrice.Currency() != currency ||
			!obligation.StandalonePrice.Amount().IsPositive() {
			return Contract{}, ErrInvalidObligation
		}
		if obligation.RecognitionPattern != PointInTime && obligation.RecognitionPattern != OverTime {
			return Contract{}, ErrInvalidObligation
		}
		if obligation.RecognitionPattern == OverTime &&
			(dateOnly(obligation.StartDate).After(dateOnly(obligation.EndDate)) ||
				obligation.StartDate.IsZero() || obligation.EndDate.IsZero()) {
			return Contract{}, ErrInvalidPeriod
		}
		if obligation.RecognitionPattern == PointInTime && obligation.StartDate.IsZero() {
			return Contract{}, ErrInvalidPeriod
		}
		standaloneTotal = standaloneTotal.Add(obligation.StandalonePrice.Amount())
	}

	allocations, err := allocate(transactionPrice, obligations, standaloneTotal)
	if err != nil {
		return Contract{}, err
	}
	zero, err := types.Zero(currency)
	if err != nil {
		return Contract{}, err
	}
	copied := append([]PerformanceObligation(nil), obligations...)
	recognizedPrices := make(map[uuid.UUID]types.Money, len(obligations))
	for _, obligation := range obligations {
		recognizedPrices[obligation.ID] = zero
	}
	return Contract{
		ID:               id,
		CustomerID:       customerID,
		Currency:         currency,
		TransactionPrice: transactionPrice,
		Obligations:      copied,
		AllocatedPrices:  allocations,
		BilledAmount:     zero,
		RecognizedAmount: zero,
		Status:           ContractStatusActive,
		RecognizedPrices: recognizedPrices,
	}, nil
}

func (c Contract) Validate() error {
	if c.ID == uuid.Nil || c.CustomerID == uuid.Nil || c.Currency == "" ||
		c.TransactionPrice.Currency() != c.Currency || !c.TransactionPrice.Amount().IsPositive() ||
		len(c.Obligations) == 0 || len(c.AllocatedPrices) != len(c.Obligations) {
		return ErrInvalidContract
	}
	if c.Assessment != nil && (strings.TrimSpace(c.Assessment.Source) == "" ||
		strings.TrimSpace(c.Assessment.EvidenceReference) == "" || c.Assessment.EffectiveDate.IsZero()) {
		return ErrInvalidContract
	}
	for i, estimate := range c.VariableConsiderationHistory {
		if err := estimate.validateForAssessment(); err != nil || estimate.FinalAmount.Currency() != c.Currency {
			return ErrInvalidContract
		}
		if c.Assessment != nil && estimate.AsOfDate.Before(c.Assessment.EffectiveDate) {
			return ErrInvalidContract
		}
		zero, err := types.Zero(c.Currency)
		if err != nil {
			return err
		}
		if i == 0 {
			if estimate.PreviousFinalAmount != nil || !estimate.ChangeFromPrevious.Equal(zero) {
				return ErrInvalidContract
			}
			continue
		}
		previous := c.VariableConsiderationHistory[i-1]
		if !estimate.AsOfDate.After(previous.AsOfDate) || estimate.PreviousFinalAmount == nil ||
			!estimate.PreviousFinalAmount.Equal(previous.FinalAmount) {
			return ErrInvalidContract
		}
		expectedChange, err := estimate.FinalAmount.Subtract(previous.FinalAmount)
		if err != nil || !estimate.ChangeFromPrevious.Equal(expectedChange) {
			return ErrInvalidContract
		}
	}
	if c.InitialFinancingComponent != nil {
		if err := c.InitialFinancingComponent.validateForContract(c.ID, c.Currency); err != nil {
			return ErrInvalidContract
		}
	}
	seenModifications := make(map[uuid.UUID]struct{}, len(c.ModificationHistory))
	for i, record := range c.ModificationHistory {
		mod := record.Modification
		if mod.ID == uuid.Nil || mod.ContractID != c.ID || mod.Date.IsZero() ||
			strings.TrimSpace(mod.Description) == "" || strings.TrimSpace(mod.AssessmentSource) == "" ||
			strings.TrimSpace(mod.EvidenceReference) == "" || record.ResultingContractID == uuid.Nil ||
			record.PreviousTransactionPrice.Currency() != c.Currency || !record.PreviousTransactionPrice.Amount().IsPositive() ||
			record.NewTransactionPrice.Currency() != c.Currency || !record.NewTransactionPrice.Amount().IsPositive() ||
			record.RecognizedAmountBefore.Currency() != c.Currency || record.RecognizedAmountBefore.IsNegative() ||
			record.RecognizedAmountAfter.Currency() != c.Currency || record.RecognizedAmountAfter.IsNegative() ||
			(record.Modification.Type != ModificationSeparateContract && record.Modification.Type != ModificationProspective &&
				record.Modification.Type != ModificationCumulativeCatchUp) {
			return ErrInvalidContract
		}
		if _, exists := seenModifications[mod.ID]; exists {
			return ErrInvalidContract
		}
		if i > 0 {
			previous := c.ModificationHistory[i-1]
			if !mod.Date.After(previous.Modification.Date) ||
				(!previous.ReversedAt.IsZero() && !mod.Date.After(previous.ReversedAt)) {
				return ErrInvalidContract
			}
		}
		seenModifications[mod.ID] = struct{}{}
		if mod.UpdatedProgress != nil {
			if mod.UpdatedProgress.IsNegative() || mod.UpdatedProgress.GreaterThan(decimal.NewFromInt(1)) {
				return ErrInvalidContract
			}
		}
		if mod.AdditionalPrice.Currency() != c.Currency || mod.AdditionalPrice.IsNegative() ||
			(mod.Type == ModificationCumulativeCatchUp && mod.UpdatedProgress == nil) ||
			(mod.Type != ModificationCumulativeCatchUp && mod.UpdatedProgress != nil) ||
			(mod.Type == ModificationSeparateContract && record.ResultingContractID == c.ID) ||
			(mod.Type != ModificationSeparateContract && record.ResultingContractID != c.ID) {
			return ErrInvalidContract
		}
		if mod.Type == ModificationSeparateContract && len(mod.AdditionalObligations) == 0 {
			return ErrInvalidContract
		}
		if len(record.PreviousObligations) == 0 ||
			len(record.PreviousAllocatedPrices) != len(record.PreviousObligations) ||
			len(record.PreviousRecognizedPrices) != len(record.PreviousObligations) ||
			len(record.NewObligations) == 0 ||
			len(record.NewAllocatedPrices) != len(record.NewObligations) ||
			len(record.NewRecognizedPrices) != len(record.NewObligations) ||
			record.BilledAmountBefore.Currency() != c.Currency || record.BilledAmountBefore.IsNegative() {
			return ErrInvalidContract
		}
		previousAllocatedTotal, previousRecognizedTotal, err := validateModificationSnapshot(
			record.PreviousObligations, record.PreviousAllocatedPrices, record.PreviousRecognizedPrices, c.Currency,
		)
		if err != nil || !previousAllocatedTotal.Equal(record.PreviousTransactionPrice.Amount()) ||
			previousRecognizedTotal.GreaterThan(record.RecognizedAmountBefore.Amount()) {
			return ErrInvalidContract
		}
		newAllocatedTotal, newRecognizedTotal, err := validateModificationSnapshot(
			record.NewObligations, record.NewAllocatedPrices, record.NewRecognizedPrices, c.Currency,
		)
		if err != nil || !newAllocatedTotal.Equal(record.NewTransactionPrice.Amount()) ||
			newRecognizedTotal.GreaterThan(record.RecognizedAmountAfter.Amount()) {
			return ErrInvalidContract
		}
		if !record.ReversedAt.IsZero() {
			catchUpDelta := record.RecognizedAmountAfter.Amount().Sub(record.RecognizedAmountBefore.Amount())
			if !record.ReversedAt.After(mod.Date) || strings.TrimSpace(record.ReversalSource) == "" ||
				strings.TrimSpace(record.ReversalEvidenceReference) == "" ||
				(mod.Type == ModificationCumulativeCatchUp && catchUpDelta.IsZero() && record.ReversalJournalEntryID != uuid.Nil) ||
				(mod.Type == ModificationCumulativeCatchUp && !catchUpDelta.IsZero() && record.ReversalJournalEntryID == uuid.Nil) ||
				(mod.Type == ModificationProspective && record.ReversalJournalEntryID != uuid.Nil) {
				return ErrInvalidContract
			}
		} else if record.ReversalSource != "" || record.ReversalEvidenceReference != "" || record.ReversalJournalEntryID != uuid.Nil {
			return ErrInvalidContract
		}
		for _, obligation := range mod.AdditionalObligations {
			if obligation.ID == uuid.Nil || obligation.Description == "" || obligation.StandalonePrice.Currency() != c.Currency ||
				!obligation.StandalonePrice.Amount().IsPositive() {
				return ErrInvalidContract
			}
		}
	}
	if c.BilledAmount.Currency() != c.Currency || c.RecognizedAmount.Currency() != c.Currency ||
		c.BilledAmount.IsNegative() || c.RecognizedAmount.IsNegative() {
		return ErrInvalidContract
	}
	total := decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(c.Obligations))
	for _, obligation := range c.Obligations {
		if obligation.ID == uuid.Nil || obligation.Description == "" ||
			obligation.StandalonePrice.Currency() != c.Currency ||
			!obligation.StandalonePrice.Amount().IsPositive() {
			return ErrInvalidObligation
		}
		if obligation.RecognitionPattern != PointInTime && obligation.RecognitionPattern != OverTime {
			return ErrInvalidObligation
		}
		if obligation.RecognitionPattern == OverTime &&
			(obligation.StartDate.IsZero() || obligation.EndDate.IsZero() ||
				dateOnly(obligation.StartDate).After(dateOnly(obligation.EndDate))) {
			return ErrInvalidPeriod
		}
		if obligation.RecognitionPattern == PointInTime && obligation.StartDate.IsZero() {
			return ErrInvalidPeriod
		}
		if _, exists := seen[obligation.ID]; exists {
			return ErrInvalidObligation
		}
		seen[obligation.ID] = struct{}{}
		allocated, ok := c.AllocatedPrices[obligation.ID]
		if !ok || allocated.Currency() != c.Currency || allocated.IsNegative() {
			return ErrInvalidContract
		}
		total = total.Add(allocated.Amount())
	}
	if !total.Equal(c.TransactionPrice.Amount().RoundBank(types.CurrencyMinorUnit(c.Currency))) {
		return ErrInvalidContract
	}
	if c.BilledAmount.GreaterThan(c.TransactionPrice) ||
		c.RecognizedAmount.GreaterThan(c.TransactionPrice) {
		return ErrRecognitionExceeded
	}
	if c.Status != "" && c.Status != ContractStatusDraft &&
		c.Status != ContractStatusActive && c.Status != ContractStatusModified &&
		c.Status != ContractStatusSatisfied {
		return ErrInvalidContract
	}
	seenRecognitionEvents := make(map[uuid.UUID]struct{}, len(c.RecognitionEventHistory))
	for _, event := range c.RecognitionEventHistory {
		if event.EventID == uuid.Nil || len(event.PayloadHash) != 64 ||
			uuid.UUID(event.Entry.ID) == uuid.Nil || event.Entry.ReferenceID != event.EventID.String() ||
			event.Entry.SourceModule != "ifrs15" {
			return ErrInvalidContract
		}
		if _, err := hex.DecodeString(event.PayloadHash); err != nil {
			return ErrInvalidContract
		}
		if _, exists := seenRecognitionEvents[event.EventID]; exists {
			return ErrInvalidContract
		}
		seenRecognitionEvents[event.EventID] = struct{}{}
	}
	return nil
}

// AllocateTransactionPrice exposes relative-SSP allocation for callers that
// need to preview the five-step allocation before creating a contract.
func AllocateTransactionPrice(transactionPrice types.Money, obligations []PerformanceObligation) (map[uuid.UUID]types.Money, error) {
	if transactionPrice.Currency() == "" || !transactionPrice.Amount().IsPositive() || len(obligations) == 0 {
		return nil, ErrInvalidAmount
	}
	var err error
	transactionPrice, err = transactionPrice.Rounded()
	if err != nil || !transactionPrice.Amount().IsPositive() {
		return nil, ErrInvalidAmount
	}
	total := decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(obligations))
	for _, obligation := range obligations {
		if obligation.ID == uuid.Nil || obligation.StandalonePrice.Currency() != transactionPrice.Currency() ||
			!obligation.StandalonePrice.Amount().IsPositive() {
			return nil, ErrInvalidObligation
		}
		if _, ok := seen[obligation.ID]; ok {
			return nil, ErrInvalidObligation
		}
		seen[obligation.ID] = struct{}{}
		total = total.Add(obligation.StandalonePrice.Amount())
	}
	return allocate(transactionPrice, obligations, total)
}

type allocationRemainder struct {
	index    int
	fraction decimal.Decimal
}

func allocate(price types.Money, obligations []PerformanceObligation, sspTotal decimal.Decimal) (map[uuid.UUID]types.Money, error) {
	unit := decimal.New(1, -types.CurrencyMinorUnit(price.Currency()))
	totalUnits := price.Amount().Div(unit)
	if !totalUnits.IsPositive() || sspTotal.IsZero() {
		return nil, ErrInvalidAmount
	}
	units := make([]decimal.Decimal, len(obligations))
	remainders := make([]allocationRemainder, len(obligations))
	allocatedUnits := decimal.Zero
	for i, obligation := range obligations {
		exact := totalUnits.Mul(obligation.StandalonePrice.Amount()).Div(sspTotal)
		units[i] = exact.Floor()
		allocatedUnits = allocatedUnits.Add(units[i])
		remainders[i] = allocationRemainder{index: i, fraction: exact.Sub(units[i])}
	}
	sort.SliceStable(remainders, func(i, j int) bool {
		return remainders[i].fraction.GreaterThan(remainders[j].fraction)
	})
	left := totalUnits.Sub(allocatedUnits).IntPart()
	for i := int64(0); i < left; i++ {
		units[remainders[i%int64(len(remainders))].index] =
			units[remainders[i%int64(len(remainders))].index].Add(decimal.NewFromInt(1))
	}

	result := make(map[uuid.UUID]types.Money, len(obligations))
	for i, obligation := range obligations {
		amount, err := types.NewMoney(units[i].Mul(unit), price.Currency())
		if err != nil {
			return nil, err
		}
		result[obligation.ID] = amount
	}
	return result, nil
}

// Schedule builds a dated recognition schedule for one obligation of the
// contract. The exported BuildRecognitionSchedule in schedule.go carries the
// same algorithm for callers that already hold the obligation.
func (c Contract) Schedule(obligationID uuid.UUID, frequency ScheduleFrequency) ([]RevenueScheduleEntry, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var obligation *PerformanceObligation
	for i := range c.Obligations {
		if c.Obligations[i].ID == obligationID {
			obligation = &c.Obligations[i]
			break
		}
	}
	if obligation == nil {
		return nil, ErrObligationNotFound
	}
	return BuildRecognitionSchedule(c, *obligation, frequency)
}

func UpdateScheduleStatus(entries []RevenueScheduleEntry, throughDate time.Time) []RevenueScheduleEntry {
	result := append([]RevenueScheduleEntry(nil), entries...)
	throughDate = dateOnly(throughDate)
	for i := range result {
		if !dateOnly(result[i].RecognitionDate).After(throughDate) {
			result[i].Status = ScheduleRecognized
		} else {
			result[i].Status = ScheduleDeferred
		}
	}
	return result
}

func (c Contract) ApplyBilling(amount types.Money) (Contract, error) {
	if err := c.validateAmount(amount); err != nil {
		return Contract{}, err
	}
	billed, err := c.BilledAmount.Add(amount)
	if err != nil {
		return Contract{}, err
	}
	if billed.GreaterThan(c.TransactionPrice) {
		return Contract{}, ErrInvalidAmount
	}
	c.BilledAmount = billed
	return c, nil
}

func (c Contract) ApplyRecognition(amount types.Money) (Contract, error) {
	if err := c.validateAmount(amount); err != nil {
		return Contract{}, err
	}
	recognized, err := c.RecognizedAmount.Add(amount)
	if err != nil {
		return Contract{}, err
	}
	if recognized.GreaterThan(c.TransactionPrice) {
		return Contract{}, ErrRecognitionExceeded
	}
	c.RecognizedAmount = recognized
	if c.RecognizedAmount.Equal(c.TransactionPrice) {
		c.Status = ContractStatusSatisfied
	}
	return c, nil
}

func (c Contract) ContractBalances() (asset, liability types.Money, err error) {
	if err = c.Validate(); err != nil {
		return types.Money{}, types.Money{}, err
	}
	difference, err := c.RecognizedAmount.Subtract(c.BilledAmount)
	if err != nil {
		return types.Money{}, types.Money{}, err
	}
	zero, err := types.Zero(c.Currency)
	if err != nil {
		return types.Money{}, types.Money{}, err
	}
	if difference.IsNegative() {
		liability, multiplyErr := difference.Multiply(decimal.NewFromInt(-1))
		return zero, liability, multiplyErr
	}
	return difference, zero, nil
}

func (c Contract) validateAmount(amount types.Money) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if amount.Currency() != c.Currency || !amount.Amount().IsPositive() {
		return ErrInvalidAmount
	}
	return nil
}

// BuildRecognitionJournal debits deferred revenue first and records any
// unbilled earned portion as a contract asset, with earned revenue credited.
func BuildRecognitionJournal(c Contract, amount types.Money, journalID uuid.UUID, date time.Time, revenueAccount, contractLiabilityAccount, contractAssetAccount uuid.UUID) (journal.JournalEntry, error) {
	if err := c.validateAmount(amount); err != nil {
		return journal.JournalEntry{}, err
	}
	if _, err := c.ApplyRecognition(amount); err != nil {
		return journal.JournalEntry{}, err
	}
	if journalID == uuid.Nil || revenueAccount == uuid.Nil || contractLiabilityAccount == uuid.Nil ||
		contractAssetAccount == uuid.Nil || date.IsZero() {
		return journal.JournalEntry{}, ErrInvalidContract
	}
	liability := c.BilledAmount.Amount().Sub(c.RecognizedAmount.Amount())
	if liability.IsNegative() {
		liability = decimal.Zero
	}
	deferredDebit := decimal.Min(liability, amount.Amount())
	assetDebit := amount.Amount().Sub(deferredDebit)
	lines := make([]journal.EntryLine, 0, 3)
	if deferredDebit.IsPositive() {
		debit, err := types.NewMoney(deferredDebit, c.Currency)
		if err != nil {
			return journal.JournalEntry{}, err
		}
		lines = append(lines, debitLine(contractLiabilityAccount, debit, nil))
	}
	if assetDebit.IsPositive() {
		debit, err := types.NewMoney(assetDebit, c.Currency)
		if err != nil {
			return journal.JournalEntry{}, err
		}
		lines = append(lines, debitLine(contractAssetAccount, debit, nil))
	}
	credit, err := types.NewMoney(amount.Amount(), c.Currency)
	if err != nil {
		return journal.JournalEntry{}, err
	}
	lines = append(lines, creditLine(revenueAccount, credit, nil))
	return newJournalEntry(journalID, date, "ifrs15", lines)
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func cloneContract(contract Contract) Contract {
	contract.Obligations = append([]PerformanceObligation(nil), contract.Obligations...)
	contract.VariableConsiderationHistory = cloneVariableEstimateHistory(contract.VariableConsiderationHistory)
	contract.ModificationHistory = cloneModificationHistory(contract.ModificationHistory)
	contract.RecognitionEventHistory = cloneRecognitionEventHistory(contract.RecognitionEventHistory)
	if contract.InitialFinancingComponent != nil {
		component := *contract.InitialFinancingComponent
		component.Schedule = append([]FinancingSchedulePeriod(nil), component.Schedule...)
		contract.InitialFinancingComponent = &component
	}
	if contract.Assessment != nil {
		assessment := *contract.Assessment
		contract.Assessment = &assessment
	}
	contract.AllocatedPrices = cloneMoneyMap(contract.AllocatedPrices)
	if contract.RecognizedPrices != nil {
		contract.RecognizedPrices = cloneMoneyMap(contract.RecognizedPrices)
	}
	return contract
}

func cloneRecognitionEventHistory(history []RecognitionEventRecord) []RecognitionEventRecord {
	if history == nil {
		return nil
	}
	cloned := append([]RecognitionEventRecord(nil), history...)
	for i := range cloned {
		cloned[i].Entry = cloned[i].Entry.Clone()
	}
	return cloned
}

func cloneContractModification(modification ContractModification) ContractModification {
	modification.AdditionalObligations = append([]PerformanceObligation(nil), modification.AdditionalObligations...)
	if modification.UpdatedProgress != nil {
		progress := *modification.UpdatedProgress
		modification.UpdatedProgress = &progress
	}
	return modification
}

func cloneModificationHistory(history []ContractModificationRecord) []ContractModificationRecord {
	if history == nil {
		return nil
	}
	cloned := make([]ContractModificationRecord, len(history))
	copy(cloned, history)
	for i := range cloned {
		cloned[i].Modification = cloneContractModification(cloned[i].Modification)
		cloned[i].PreviousObligations = append([]PerformanceObligation(nil), cloned[i].PreviousObligations...)
		cloned[i].PreviousAllocatedPrices = cloneMoneyMap(cloned[i].PreviousAllocatedPrices)
		cloned[i].PreviousRecognizedPrices = cloneMoneyMap(cloned[i].PreviousRecognizedPrices)
		cloned[i].NewObligations = append([]PerformanceObligation(nil), cloned[i].NewObligations...)
		cloned[i].NewAllocatedPrices = cloneMoneyMap(cloned[i].NewAllocatedPrices)
		cloned[i].NewRecognizedPrices = cloneMoneyMap(cloned[i].NewRecognizedPrices)
	}
	return cloned
}

func cloneMoneyMap(values map[uuid.UUID]types.Money) map[uuid.UUID]types.Money {
	if values == nil {
		return nil
	}
	cloned := make(map[uuid.UUID]types.Money, len(values))
	for id, amount := range values {
		cloned[id] = amount
	}
	return cloned
}

func sameMoneyMap(left, right map[uuid.UUID]types.Money) bool {
	if len(left) != len(right) {
		return false
	}
	for id, amount := range left {
		other, ok := right[id]
		if !ok || !amount.Equal(other) {
			return false
		}
	}
	return true
}

func sameObligations(left, right []PerformanceObligation) bool {
	if len(left) != len(right) {
		return false
	}
	byID := make(map[uuid.UUID]PerformanceObligation, len(right))
	for _, obligation := range right {
		byID[obligation.ID] = obligation
	}
	for _, obligation := range left {
		other, ok := byID[obligation.ID]
		if !ok || obligation.Description != other.Description ||
			obligation.RecognitionPattern != other.RecognitionPattern ||
			!obligation.StartDate.Equal(other.StartDate) || !obligation.EndDate.Equal(other.EndDate) ||
			!obligation.StandalonePrice.Equal(other.StandalonePrice) {
			return false
		}
	}
	return true
}

func validateModificationSnapshot(
	obligations []PerformanceObligation,
	allocatedPrices, recognizedPrices map[uuid.UUID]types.Money,
	currency string,
) (decimal.Decimal, decimal.Decimal, error) {
	allocatedTotal, recognizedTotal := decimal.Zero, decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(obligations))
	for _, obligation := range obligations {
		allocated, allocatedOK := allocatedPrices[obligation.ID]
		recognized, recognizedOK := recognizedPrices[obligation.ID]
		if obligation.ID == uuid.Nil || !allocatedOK || !recognizedOK ||
			allocated.Currency() != currency || allocated.IsNegative() ||
			recognized.Currency() != currency || recognized.IsNegative() || recognized.GreaterThan(allocated) {
			return decimal.Zero, decimal.Zero, ErrInvalidContract
		}
		if _, exists := seen[obligation.ID]; exists {
			return decimal.Zero, decimal.Zero, ErrInvalidContract
		}
		seen[obligation.ID] = struct{}{}
		allocatedTotal = allocatedTotal.Add(allocated.Amount())
		recognizedTotal = recognizedTotal.Add(recognized.Amount())
	}
	return allocatedTotal, recognizedTotal, nil
}
