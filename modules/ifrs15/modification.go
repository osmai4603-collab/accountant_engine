package ifrs15

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidModification                  = errors.New("invalid contract modification")
	ErrModificationNotReversible            = errors.New("contract modification cannot be reversed in the current contract state")
	ErrModificationReversalRequiresAccounts = errors.New("catch-up modification reversal requires journal accounts")
)

type ModificationType string

const (
	// ModificationSeparateContract is accounted for as a separate contract under IFRS 15.20
	// when additional distinct goods/services are added at standalone selling prices.
	ModificationSeparateContract ModificationType = "separate_contract"

	// ModificationProspective is accounted for prospectively under IFRS 15.21(a)
	// (termination of existing contract and creation of a new contract) when remaining goods/services are distinct.
	ModificationProspective ModificationType = "prospective"

	// ModificationCumulativeCatchUp is accounted for with a cumulative catch-up adjustment under IFRS 15.21(b)
	// when remaining goods/services are not distinct.
	ModificationCumulativeCatchUp ModificationType = "cumulative_catch_up"
)

type ContractModification struct {
	ID                    uuid.UUID               `json:"id"`
	ContractID            uuid.UUID               `json:"contract_id"`
	Type                  ModificationType        `json:"type"`
	Date                  time.Time               `json:"date"`
	Description           string                  `json:"description"`
	AssessmentSource      string                  `json:"assessment_source"`
	EvidenceReference     string                  `json:"evidence_reference"`
	AdditionalPrice       types.Money             `json:"additional_price"`
	AdditionalObligations []PerformanceObligation `json:"additional_obligations,omitempty"`

	// For CumulativeCatchUp:
	UpdatedProgress *decimal.Decimal `json:"updated_progress,omitempty"` // Between 0 and 1
}

// ContractModificationRecord retains the approved modification input and the
// carrying values before and after its accounting treatment.
type ContractModificationRecord struct {
	Modification              ContractModification      `json:"modification"`
	ResultingContractID       uuid.UUID                 `json:"resulting_contract_id"`
	PreviousTransactionPrice  types.Money               `json:"previous_transaction_price"`
	NewTransactionPrice       types.Money               `json:"new_transaction_price"`
	RecognizedAmountBefore    types.Money               `json:"recognized_amount_before"`
	RecognizedAmountAfter     types.Money               `json:"recognized_amount_after"`
	BilledAmountBefore        types.Money               `json:"billed_amount_before"`
	PreviousStatus            ContractStatus            `json:"previous_status"`
	NewStatus                 ContractStatus            `json:"new_status"`
	PreviousObligations       []PerformanceObligation   `json:"previous_obligations"`
	PreviousAllocatedPrices   map[uuid.UUID]types.Money `json:"previous_allocated_prices"`
	PreviousRecognizedPrices  map[uuid.UUID]types.Money `json:"previous_recognized_prices"`
	NewObligations            []PerformanceObligation   `json:"new_obligations"`
	NewAllocatedPrices        map[uuid.UUID]types.Money `json:"new_allocated_prices"`
	NewRecognizedPrices       map[uuid.UUID]types.Money `json:"new_recognized_prices"`
	ReversedAt                time.Time                 `json:"reversed_at,omitempty"`
	ReversalSource            string                    `json:"reversal_source,omitempty"`
	ReversalEvidenceReference string                    `json:"reversal_evidence_reference,omitempty"`
	ReversalJournalEntryID    uuid.UUID                 `json:"reversal_journal_entry_id,omitempty"`
}

func validateModification(existing Contract, mod ContractModification) error {
	if mod.ID == uuid.Nil || mod.ContractID != existing.ID || mod.Date.IsZero() ||
		strings.TrimSpace(mod.Description) == "" || strings.TrimSpace(mod.AssessmentSource) == "" ||
		strings.TrimSpace(mod.EvidenceReference) == "" {
		return ErrInvalidModification
	}
	if mod.Type != ModificationSeparateContract && mod.Type != ModificationProspective &&
		mod.Type != ModificationCumulativeCatchUp {
		return ErrInvalidModification
	}
	for _, record := range existing.ModificationHistory {
		if record.Modification.ID == mod.ID || !mod.Date.After(record.Modification.Date) ||
			(!record.ReversedAt.IsZero() && !mod.Date.After(record.ReversedAt)) {
			return ErrInvalidModification
		}
	}
	return nil
}

func modificationRecord(before, after Contract, mod ContractModification, resultingContractID uuid.UUID) ContractModificationRecord {
	return ContractModificationRecord{
		Modification:             cloneContractModification(mod),
		ResultingContractID:      resultingContractID,
		PreviousTransactionPrice: before.TransactionPrice,
		NewTransactionPrice:      after.TransactionPrice,
		RecognizedAmountBefore:   before.RecognizedAmount,
		RecognizedAmountAfter:    after.RecognizedAmount,
		BilledAmountBefore:       before.BilledAmount,
		PreviousStatus:           before.Status,
		NewStatus:                after.Status,
		PreviousObligations:      append([]PerformanceObligation(nil), before.Obligations...),
		PreviousAllocatedPrices:  cloneMoneyMap(before.AllocatedPrices),
		PreviousRecognizedPrices: cloneMoneyMap(before.RecognizedPrices),
		NewObligations:           append([]PerformanceObligation(nil), after.Obligations...),
		NewAllocatedPrices:       cloneMoneyMap(after.AllocatedPrices),
		NewRecognizedPrices:      cloneMoneyMap(after.RecognizedPrices),
	}
}

// ReverseLatestContractModification restores the exact pre-modification
// contract snapshot when no subsequent billing, recognition, or modification
// has changed it. Catch-up reversals also return the opposite journal draft.
// Separate-contract reversal is deliberately rejected because it must cancel
// the linked contract and its postings through the host's store/application.
func ReverseLatestContractModification(
	contract Contract,
	modificationID uuid.UUID,
	reversalDate time.Time,
	reversalSource, evidenceReference string,
	journalID, revenueAccountID, contractAssetAccountID, contractLiabilityAccountID uuid.UUID,
) (Contract, journal.JournalEntry, error) {
	if err := contract.Validate(); err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if modificationID == uuid.Nil || reversalDate.IsZero() ||
		strings.TrimSpace(reversalSource) == "" || strings.TrimSpace(evidenceReference) == "" ||
		len(contract.ModificationHistory) == 0 {
		return Contract{}, journal.JournalEntry{}, ErrInvalidModification
	}
	lastIndex := len(contract.ModificationHistory) - 1
	record := contract.ModificationHistory[lastIndex]
	if record.Modification.ID != modificationID || record.Modification.Type == ModificationSeparateContract ||
		!reversalDate.After(record.Modification.Date) || !record.ReversedAt.IsZero() ||
		!contract.TransactionPrice.Equal(record.NewTransactionPrice) ||
		!contract.RecognizedAmount.Equal(record.RecognizedAmountAfter) ||
		!contract.BilledAmount.Equal(record.BilledAmountBefore) || contract.Status != record.NewStatus ||
		!sameObligations(contract.Obligations, record.NewObligations) ||
		!sameMoneyMap(contract.AllocatedPrices, record.NewAllocatedPrices) ||
		!sameMoneyMap(contract.RecognizedPrices, record.NewRecognizedPrices) {
		return Contract{}, journal.JournalEntry{}, ErrModificationNotReversible
	}

	var reversalEntry journal.JournalEntry
	if record.Modification.Type == ModificationCumulativeCatchUp {
		adjustment, err := record.RecognizedAmountAfter.Subtract(record.RecognizedAmountBefore)
		if err != nil {
			return Contract{}, journal.JournalEntry{}, err
		}
		if !adjustment.Amount().IsZero() && (journalID == uuid.Nil || revenueAccountID == uuid.Nil ||
			contractAssetAccountID == uuid.Nil || contractLiabilityAccountID == uuid.Nil) {
			return Contract{}, journal.JournalEntry{}, ErrModificationReversalRequiresAccounts
		}
		if adjustment.Amount().IsPositive() {
			customerID := contract.CustomerID
			reversalEntry, err = newJournalEntry(journalID, reversalDate, "ifrs15-catch-up-reversal", []journal.EntryLine{
				debitLine(revenueAccountID, adjustment, &customerID),
				creditLine(contractAssetAccountID, adjustment, &customerID),
			})
		} else if adjustment.Amount().IsNegative() {
			amount, moneyErr := adjustment.Multiply(decimal.NewFromInt(-1))
			if moneyErr != nil {
				return Contract{}, journal.JournalEntry{}, moneyErr
			}
			customerID := contract.CustomerID
			reversalEntry, err = newJournalEntry(journalID, reversalDate, "ifrs15-catch-up-reversal", []journal.EntryLine{
				debitLine(contractLiabilityAccountID, amount, &customerID),
				creditLine(revenueAccountID, amount, &customerID),
			})
		}
		if err != nil {
			return Contract{}, journal.JournalEntry{}, err
		}
	}

	restored := cloneContract(contract)
	restored.TransactionPrice = record.PreviousTransactionPrice
	restored.RecognizedAmount = record.RecognizedAmountBefore
	restored.Obligations = append([]PerformanceObligation(nil), record.PreviousObligations...)
	restored.AllocatedPrices = cloneMoneyMap(record.PreviousAllocatedPrices)
	restored.RecognizedPrices = cloneMoneyMap(record.PreviousRecognizedPrices)
	restored.Status = record.PreviousStatus
	record.ReversedAt = reversalDate.UTC()
	record.ReversalSource = strings.TrimSpace(reversalSource)
	record.ReversalEvidenceReference = strings.TrimSpace(evidenceReference)
	record.ReversalJournalEntryID = uuid.UUID(reversalEntry.ID)
	restored.ModificationHistory[lastIndex] = record
	if err := restored.Validate(); err != nil {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("validate reversed contract: %w", err)
	}
	return cloneContract(restored), reversalEntry, nil
}

// ApplySeparateContractModification handles IFRS 15.20:
// Creates a new separate contract for the additional distinct obligations.
// The existing contract is unchanged and continues on its original terms.
func ApplySeparateContractModification(
	existing Contract,
	mod ContractModification,
	newContractID uuid.UUID,
) (Contract, Contract, error) {
	if err := existing.Validate(); err != nil {
		return Contract{}, Contract{}, err
	}
	if newContractID == uuid.Nil {
		return Contract{}, Contract{}, ErrInvalidModification
	}
	if err := validateModification(existing, mod); err != nil {
		return Contract{}, Contract{}, err
	}
	if mod.Type != ModificationSeparateContract {
		return Contract{}, Contract{}, fmt.Errorf("%w: expected separate_contract, got %q", ErrInvalidModification, mod.Type)
	}
	if len(mod.AdditionalObligations) == 0 {
		return Contract{}, Contract{}, fmt.Errorf("%w: separate contract requires additional obligations", ErrInvalidObligation)
	}
	if mod.AdditionalPrice.Currency() != existing.Currency || !mod.AdditionalPrice.Amount().IsPositive() {
		return Contract{}, Contract{}, fmt.Errorf("%w: invalid additional price", ErrInvalidAmount)
	}

	newContract, err := NewContract(newContractID, existing.CustomerID, mod.AdditionalPrice, mod.AdditionalObligations)
	if err != nil {
		return Contract{}, Contract{}, fmt.Errorf("create separate contract: %w", err)
	}

	original := cloneContract(existing)
	original.ModificationHistory = append(original.ModificationHistory, modificationRecord(existing, existing, mod, newContractID))
	if err := original.Validate(); err != nil {
		return Contract{}, Contract{}, fmt.Errorf("validate separate modification record: %w", err)
	}
	return cloneContract(original), newContract, nil
}

// ApplyProspectiveModification handles IFRS 15.21(a):
// Remaining distinct goods/services are treated as a termination of the old contract and creation of a new contract.
// Previously recognized revenue remains unchanged. The remaining unearned consideration plus additional price
// is allocated across remaining (unsatisfied/partially satisfied) and new obligations.
func ApplyProspectiveModification(
	existing Contract,
	mod ContractModification,
) (Contract, error) {
	if err := existing.Validate(); err != nil {
		return Contract{}, err
	}
	if err := validateModification(existing, mod); err != nil {
		return Contract{}, err
	}
	if mod.Type != ModificationProspective {
		return Contract{}, fmt.Errorf("%w: expected prospective modification, got %q", ErrInvalidModification, mod.Type)
	}
	currency := existing.Currency
	if mod.AdditionalPrice.Currency() != currency || mod.AdditionalPrice.IsNegative() {
		return Contract{}, fmt.Errorf("%w: additional price currency mismatch or negative", ErrInvalidAmount)
	}

	// 1. Calculate remaining unrecognized consideration from existing contract
	unrecognizedOld, err := existing.TransactionPrice.Subtract(existing.RecognizedAmount)
	if err != nil {
		return Contract{}, err
	}

	// 2. Total remaining consideration to allocate = UnrecognizedOld + AdditionalPrice
	remainingTotal, err := unrecognizedOld.Add(mod.AdditionalPrice)
	if err != nil {
		return Contract{}, err
	}
	if !remainingTotal.Amount().IsPositive() {
		return Contract{}, fmt.Errorf("%w: remaining consideration must be positive", ErrInvalidAmount)
	}

	// 3. Identify unsatisfied portion of existing obligations
	// Build the set of obligations for remaining allocation:
	// If an existing obligation is already fully recognized, it keeps its recognized amount and gets 0 remaining.
	// For remaining unsatisfied obligations and new obligations, we allocate remainingTotal by relative standalone prices.
	remainingObligations := make([]PerformanceObligation, 0)
	for _, obl := range existing.Obligations {
		allocated := existing.AllocatedPrices[obl.ID]
		recognized := existing.RecognizedPrices[obl.ID]
		if recognized.Amount().IsZero() && existing.RecognizedAmount.Amount().IsZero() {
			// No revenue recognized yet
			remainingObligations = append(remainingObligations, obl)
		} else if allocated.GreaterThan(recognized) {
			// Partially satisfied: standalone price for remaining portion proportional to unsatisfied amount
			unearned, _ := allocated.Subtract(recognized)
			remObl := obl
			remObl.StandalonePrice = unearned
			remainingObligations = append(remainingObligations, remObl)
		}
	}
	// Add newly promised obligations
	for _, obl := range mod.AdditionalObligations {
		if obl.StandalonePrice.Currency() != currency || !obl.StandalonePrice.Amount().IsPositive() {
			return Contract{}, fmt.Errorf("%w: invalid standalone price for added obligation %s", ErrInvalidObligation, obl.ID)
		}
		remainingObligations = append(remainingObligations, obl)
	}

	if len(remainingObligations) == 0 {
		return Contract{}, fmt.Errorf("%w: no remaining unsatisfied obligations to allocate", ErrInvalidObligation)
	}

	// 4. Allocate remainingTotal across remaining obligations
	allocatedRemaining, err := AllocateTransactionPrice(remainingTotal, remainingObligations)
	if err != nil {
		return Contract{}, fmt.Errorf("allocate remaining consideration: %w", err)
	}

	// 5. Build updated obligations list and updated allocated prices for the modified contract
	allObligations := append([]PerformanceObligation(nil), existing.Obligations...)
	allObligations = append(allObligations, mod.AdditionalObligations...)

	newAllocatedPrices := make(map[uuid.UUID]types.Money, len(allObligations))
	newRecognizedPrices := make(map[uuid.UUID]types.Money, len(allObligations))
	zero, _ := types.Zero(currency)

	for _, obl := range existing.Obligations {
		recognized := existing.RecognizedPrices[obl.ID]
		newRecognizedPrices[obl.ID] = recognized
		remAllocated, hasRem := allocatedRemaining[obl.ID]
		if hasRem {
			totalForObl, addErr := recognized.Add(remAllocated)
			if addErr != nil {
				return Contract{}, addErr
			}
			newAllocatedPrices[obl.ID] = totalForObl
		} else {
			newAllocatedPrices[obl.ID] = recognized
		}
	}
	for _, obl := range mod.AdditionalObligations {
		newRecognizedPrices[obl.ID] = zero
		remAllocated, hasRem := allocatedRemaining[obl.ID]
		if !hasRem {
			return Contract{}, fmt.Errorf("%w: missing allocation for added obligation %s", ErrInvalidContract, obl.ID)
		}
		newAllocatedPrices[obl.ID] = remAllocated
	}

	newTransactionPrice, err := existing.RecognizedAmount.Add(remainingTotal)
	if err != nil {
		return Contract{}, err
	}

	updated := Contract{
		ID:                           existing.ID,
		CustomerID:                   existing.CustomerID,
		Currency:                     currency,
		TransactionPrice:             newTransactionPrice,
		Obligations:                  allObligations,
		AllocatedPrices:              newAllocatedPrices,
		BilledAmount:                 existing.BilledAmount,
		RecognizedAmount:             existing.RecognizedAmount,
		Status:                       ContractStatusModified,
		RecognizedPrices:             newRecognizedPrices,
		Assessment:                   existing.Assessment,
		VariableConsiderationHistory: cloneVariableEstimateHistory(existing.VariableConsiderationHistory),
		InitialFinancingComponent:    existing.InitialFinancingComponent,
		ModificationHistory:          cloneModificationHistory(existing.ModificationHistory),
		RecognitionEventHistory:      cloneRecognitionEventHistory(existing.RecognitionEventHistory),
	}

	if err := updated.Validate(); err != nil {
		return Contract{}, fmt.Errorf("validate modified contract: %w", err)
	}
	updated.ModificationHistory = append(updated.ModificationHistory, modificationRecord(existing, updated, mod, updated.ID))
	if err := updated.Validate(); err != nil {
		return Contract{}, fmt.Errorf("validate prospective modification record: %w", err)
	}

	return cloneContract(updated), nil
}

// ApplyCumulativeCatchUpModification handles IFRS 15.21(b):
// Remaining goods/services are not distinct (e.g. single construction/over-time project).
// The transaction price is updated, cumulative revenue to date is recalculated based on measure of progress,
// and a catch-up journal entry is generated.
func ApplyCumulativeCatchUpModification(
	existing Contract,
	mod ContractModification,
	journalID uuid.UUID,
	revenueAccountID, contractAssetAccountID, contractLiabilityAccountID uuid.UUID,
) (Contract, journal.JournalEntry, error) {
	if err := existing.Validate(); err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if mod.UpdatedProgress == nil {
		return Contract{}, journal.JournalEntry{}, ErrInvalidModification
	}
	if err := validateModification(existing, mod); err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if mod.Type != ModificationCumulativeCatchUp {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("%w: expected cumulative_catch_up, got %q", ErrInvalidModification, mod.Type)
	}
	progress := *mod.UpdatedProgress
	if progress.IsNegative() || progress.GreaterThan(decimal.NewFromInt(1)) {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("%w: progress measure must be between 0 and 1", ErrInvalidModification)
	}
	currency := existing.Currency
	if mod.AdditionalPrice.Currency() != currency {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("%w: additional price currency mismatch", ErrInvalidAmount)
	}

	newTransactionPrice, err := existing.TransactionPrice.Add(mod.AdditionalPrice)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if !newTransactionPrice.Amount().IsPositive() {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("%w: updated transaction price must be positive", ErrInvalidAmount)
	}

	// Cumulative revenue that should have been recognized to date = NewTransactionPrice * Progress
	minorUnits := types.CurrencyMinorUnit(currency)
	cumulativeRevenueDec := newTransactionPrice.Amount().Mul(progress).RoundBank(minorUnits)
	cumulativeRevenue, err := types.NewMoney(cumulativeRevenueDec, currency)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}

	catchUpAdjustment, err := cumulativeRevenue.Subtract(existing.RecognizedAmount)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}

	var entry journal.JournalEntry
	if catchUpAdjustment.Amount().IsPositive() {
		// Cumulative catch-up increase in revenue:
		// Dr Contract Asset, Cr Revenue
		customerID := existing.CustomerID
		entry, err = newJournalEntry(journalID, mod.Date, "ifrs15-catch-up-adjustment", []journal.EntryLine{
			debitLine(contractAssetAccountID, catchUpAdjustment, &customerID),
			creditLine(revenueAccountID, catchUpAdjustment, &customerID),
		})
		if err != nil {
			return Contract{}, journal.JournalEntry{}, err
		}
	} else if catchUpAdjustment.Amount().IsNegative() {
		// Cumulative catch-up reduction in revenue:
		// Dr Revenue, Cr Contract Liability
		adjustmentAbs, _ := catchUpAdjustment.Multiply(decimal.NewFromInt(-1))
		customerID := existing.CustomerID
		entry, err = newJournalEntry(journalID, mod.Date, "ifrs15-catch-up-adjustment", []journal.EntryLine{
			debitLine(revenueAccountID, adjustmentAbs, &customerID),
			creditLine(contractLiabilityAccountID, adjustmentAbs, &customerID),
		})
		if err != nil {
			return Contract{}, journal.JournalEntry{}, err
		}
	}

	// Update allocations proportionally
	newAllocations, err := AllocateTransactionPrice(newTransactionPrice, existing.Obligations)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}

	updated := cloneContract(existing)
	updated.TransactionPrice = newTransactionPrice
	updated.AllocatedPrices = newAllocations
	updated.RecognizedAmount = cumulativeRevenue
	updated.Status = ContractStatusModified

	// Update per-obligation recognition
	if len(updated.Obligations) == 1 {
		updated.RecognizedPrices[updated.Obligations[0].ID] = cumulativeRevenue
	}

	if err := updated.Validate(); err != nil {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("validate catch-up contract: %w", err)
	}
	updated.ModificationHistory = append(updated.ModificationHistory, modificationRecord(existing, updated, mod, updated.ID))
	if err := updated.Validate(); err != nil {
		return Contract{}, journal.JournalEntry{}, fmt.Errorf("validate catch-up modification record: %w", err)
	}

	return updated, entry, nil
}
