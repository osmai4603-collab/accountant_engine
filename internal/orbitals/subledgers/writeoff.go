package subledgers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	kerneljournal "github.com/osmai4603-collab/accountant_engine/internal/kernel/journal"
	kernelposting "github.com/osmai4603-collab/accountant_engine/internal/kernel/posting"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	"github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
	"github.com/shopspring/decimal"
)

// WriteOffPostingService is retained as a source-compatible alias.
type WriteOffPostingService = SubledgerPostingService

func (l *ReceivableLedger) WriteOffAtomic(ctx context.Context, poster WriteOffPostingService, lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams, posterID string) (posting.JournalEntry, error) {
	return writeOffAtomic(ctx, l.repo, poster, l.companyID, lineID, amount, params, LineReceivable, posterID)
}

func (l *PayableLedger) WriteOffAtomic(ctx context.Context, poster WriteOffPostingService, lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams, posterID string) (posting.JournalEntry, error) {
	return writeOffAtomic(ctx, l.repo, poster, l.companyID, lineID, amount, params, LinePayable, posterID)
}

func writeOffAtomic(ctx context.Context, repo PrepareWriteOffRepository, poster WriteOffPostingService, companyID, lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams, kind LineKind, posterID string) (posting.JournalEntry, error) {
	if poster == nil {
		return posting.JournalEntry{}, ErrAtomicWriteOffPostingRequired
	}
	if companyID == uuid.Nil {
		return posting.JournalEntry{}, ErrCompanyScopeRequired
	}
	params.IdempotencyKey = strings.TrimSpace(params.IdempotencyKey)
	if params.IdempotencyKey == "" {
		return posting.JournalEntry{}, kernelposting.ErrIdempotencyKeyRequired
	}
	actorID := strings.TrimSpace(posterID)
	if actorID == "" {
		actorID = "system"
	}
	intent, err := json.Marshal(struct {
		CompanyID           string    `json:"company_id"`
		OpenLineID          string    `json:"open_line_id"`
		Kind                LineKind  `json:"kind"`
		Amount              string    `json:"amount"`
		Currency            string    `json:"currency"`
		JournalID           string    `json:"journal_id"`
		AdjustmentAccountID string    `json:"adjustment_account_id"`
		Date                time.Time `json:"date"`
		Description         string    `json:"description"`
	}{companyID.String(), lineID.String(), kind, amount.Amount().String(), amount.Currency(),
		params.JournalID.String(), params.AdjustmentAccountID.String(), params.Date, params.Description})
	if err != nil {
		return posting.JournalEntry{}, err
	}
	opts := kernelposting.PostOptions{
		ActorID:        actorID,
		Reason:         "subledger write-off",
		IdempotencyKey: params.IdempotencyKey,
		CallerPayload:  intent,
	}
	replay, found, err := poster.LookupSubledgerPosting(ctx, financialtypes.CompanyID(companyID), opts)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	if found {
		return compatibilityWriteOffEntry(replay), nil
	}

	line, err := repo.GetOpenLine(ctx, companyID, lineID)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	if line.CompanyID == uuid.Nil || line.CompanyID != companyID {
		return posting.JournalEntry{}, ErrCompanyMismatch
	}
	if line.Kind != kind || !validLineKind(kind) || line.Closed || line.PendingWriteOffID != uuid.Nil ||
		line.ControlAccountID == uuid.Nil || amount.Currency() != line.ResidualAmount.Currency() ||
		amount.IsNegative() || amount.Amount().IsZero() || amount.GreaterThan(line.ResidualAmount) ||
		params.JournalID == uuid.Nil || params.AdjustmentAccountID == uuid.Nil {
		if line.PendingWriteOffID != uuid.Nil {
			return posting.JournalEntry{}, ErrWriteOffPending
		}
		return posting.JournalEntry{}, ErrInvalidOpenLine
	}
	date := params.Date
	if date.IsZero() {
		date = time.Now().UTC()
	}
	zero, err := financialtypes.Zero(amount.Currency())
	if err != nil {
		return posting.JournalEntry{}, err
	}
	lines := writeOffJournalLines(line, params.AdjustmentAccountID, amount, zero)
	entryID := uuid.New()
	reference := writeOffReference(line.ID, entryID)
	updated := cloneOpenLine(line)
	updated.ResidualAmount, err = updated.ResidualAmount.Subtract(amount)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	if updated.WrittenOffAmount.Currency() == "" {
		updated.WrittenOffAmount = zero
	}
	updated.WrittenOffAmount, err = updated.WrittenOffAmount.Add(amount)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	updated.Closed = updated.ResidualAmount.Amount().IsZero()
	expectedData, err := json.Marshal(line)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	updatedData, err := json.Marshal(updated)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	entry := kerneljournal.JournalEntry{
		ID:                  financialtypes.JournalEntryID(entryID),
		CompanyID:           financialtypes.CompanyID(line.CompanyID),
		JournalID:           financialtypes.JournalID(params.JournalID),
		Status:              kerneljournal.EntryDraft,
		Classification:      kerneljournal.EntryClassRegular,
		EffectiveDate:       date,
		Description:         params.Description,
		SourceModule:        "subledger",
		ReferenceID:         reference,
		TransactionCurrency: amount.Currency(),
		ExchangeRate:        decimal.NewFromInt(1),
		CreatedBy:           actorID,
		CreatedAt:           time.Now().UTC(),
		Lines:               toKernelWriteOffLines(lines),
	}
	opts.Mutation = &kernelposting.AtomicPostingMutation{
		Kind:         kernelposting.AtomicMutationOpenLineWriteOff,
		CompanyID:    financialtypes.CompanyID(line.CompanyID),
		RecordID:     line.ID,
		ExpectedData: expectedData,
		UpdatedData:  updatedData,
	}
	posted, err := poster.PostSubledgerEntry(ctx, entry, opts)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	return compatibilityWriteOffEntry(posted), nil
}

func toKernelWriteOffLines(lines []posting.JournalEntryLine) []kerneljournal.EntryLine {
	converted := make([]kerneljournal.EntryLine, len(lines))
	for i, line := range lines {
		transactionAmount := line.TransactionAmount
		if transactionAmount.Currency() == "" {
			transactionAmount = line.AmountCurrency
		}
		if transactionAmount.Currency() == "" {
			transactionAmount = line.Debit
			if transactionAmount.Amount().IsZero() {
				transactionAmount = line.Credit
			}
		}
		transactionCurrency := line.TransactionCurrency
		if transactionCurrency == "" {
			transactionCurrency = transactionAmount.Currency()
		}
		rate := line.ExchangeRate
		if rate.IsZero() {
			rate = decimal.NewFromInt(1)
		}
		functionalDebit, functionalCredit := line.FunctionalDebit, line.FunctionalCredit
		if functionalDebit.Currency() == "" {
			functionalDebit = line.Debit
		}
		if functionalCredit.Currency() == "" {
			functionalCredit = line.Credit
		}
		converted[i] = kerneljournal.EntryLine{
			ID:                  financialtypes.JournalEntryLineID(line.ID),
			AccountID:           financialtypes.AccountID(line.AccountID),
			PartnerID:           convertPartnerID(line.PartnerID),
			CostCenterID:        convertCostCenterID(line.CostCenterID),
			ProjectID:           convertProjectID(line.ProjectID),
			SegmentID:           convertSegmentID(line.SegmentID),
			BusinessUnitID:      convertBusinessUnitID(line.BusinessUnitID),
			MatchingNumber:      line.MatchingNumber,
			ReconciledAmount:    line.ReconciledAmount,
			TransactionAmount:   transactionAmount,
			TransactionCurrency: transactionCurrency,
			ExchangeRate:        rate,
			FunctionalDebit:     functionalDebit,
			FunctionalCredit:    functionalCredit,
		}
	}
	return converted
}

func compatibilityWriteOffEntry(entry kerneljournal.JournalEntry) posting.JournalEntry {
	converted := posting.JournalEntry{
		ID:                  uuid.UUID(entry.ID),
		CompanyID:           uuid.UUID(entry.CompanyID),
		JournalID:           uuid.UUID(entry.JournalID),
		PeriodID:            uuid.UUID(entry.FiscalPeriodID),
		SequenceNumber:      entry.SequenceNumber,
		LegalNumber:         entry.LegalNumber,
		EntryDate:           entry.EffectiveDate,
		Date:                entry.EffectiveDate,
		PostingDate:         entry.PostingDate,
		Status:              posting.EntryStatus(entry.Status),
		SourceModule:        entry.SourceModule,
		DocumentReference:   entry.ReferenceID,
		Reference:           entry.Description,
		TransactionCurrency: entry.TransactionCurrency,
		ExchangeRate:        entry.ExchangeRate,
		CreatedBy:           entry.CreatedBy,
		CreatedAt:           entry.CreatedAt,
		UpdatedAt:           entry.UpdatedAt,
		PostedBy:            entry.PostedBy,
		PostedAt:            entry.PostedAt,
		TargetPeriodNumber:  entry.TargetPeriodNumber,
		AdjustingEntryType:  posting.AdjustingEntryType(entry.AdjustingEntryType),
		AdjustmentReason:    entry.AdjustmentReason,
		Classification:      posting.EntryClassification(entry.Classification),
		ReversalReason:      entry.ReversalReason,
		Lines:               make([]posting.JournalEntryLine, len(entry.Lines)),
	}
	for i, line := range entry.Lines {
		convertedLine := posting.JournalEntryLine{
			CompanyID:           uuid.UUID(entry.CompanyID),
			ID:                  uuid.UUID(line.ID),
			AccountID:           uuid.UUID(line.AccountID),
			MatchingNumber:      line.MatchingNumber,
			ReconciledAmount:    line.ReconciledAmount,
			TransactionAmount:   line.TransactionAmount,
			TransactionCurrency: line.TransactionCurrency,
			ExchangeRate:        line.ExchangeRate,
			FunctionalDebit:     line.FunctionalDebit,
			FunctionalCredit:    line.FunctionalCredit,
			AmountCurrency:      line.TransactionAmount,
		}
		if line.PartnerID != nil {
			id := uuid.UUID(*line.PartnerID)
			convertedLine.PartnerID = &id
		}
		if line.CostCenterID != nil {
			id := uuid.UUID(*line.CostCenterID)
			convertedLine.CostCenterID = &id
		}
		if line.ProjectID != nil {
			id := uuid.UUID(*line.ProjectID)
			convertedLine.ProjectID = &id
		}
		if line.SegmentID != nil {
			id := uuid.UUID(*line.SegmentID)
			convertedLine.SegmentID = &id
		}
		if line.BusinessUnitID != nil {
			id := uuid.UUID(*line.BusinessUnitID)
			convertedLine.BusinessUnitID = &id
		}
		if !line.FunctionalDebit.Amount().IsZero() {
			convertedLine.Debit = line.TransactionAmount
		} else {
			convertedLine.Credit = line.TransactionAmount
		}
		converted.Lines[i] = convertedLine
	}
	return converted
}

func convertPartnerID(id *uuid.UUID) *financialtypes.PartnerID {
	if id == nil {
		return nil
	}
	converted := financialtypes.PartnerID(*id)
	return &converted
}

func convertCostCenterID(id *uuid.UUID) *financialtypes.CostCenterID {
	if id == nil {
		return nil
	}
	converted := financialtypes.CostCenterID(*id)
	return &converted
}

func convertProjectID(id *uuid.UUID) *financialtypes.ProjectID {
	if id == nil {
		return nil
	}
	converted := financialtypes.ProjectID(*id)
	return &converted
}

func convertSegmentID(id *uuid.UUID) *financialtypes.SegmentID {
	if id == nil {
		return nil
	}
	converted := financialtypes.SegmentID(*id)
	return &converted
}

func convertBusinessUnitID(id *uuid.UUID) *financialtypes.BusinessUnitID {
	if id == nil {
		return nil
	}
	converted := financialtypes.BusinessUnitID(*id)
	return &converted
}

// Deprecated: Use WriteOffAtomic instead.
func (l *ReceivableLedger) PrepareWriteOff(lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams) (posting.JournalEntry, error) {
	return prepareOpenLineWriteOff(l.repo, l.companyID, lineID, amount, params, LineReceivable)
}

// Deprecated: Use WriteOffAtomic instead.
func (l *PayableLedger) PrepareWriteOff(lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams) (posting.JournalEntry, error) {
	return prepareOpenLineWriteOff(l.repo, l.companyID, lineID, amount, params, LinePayable)
}

// Deprecated: Use WriteOffAtomic instead.
func PrepareWriteOffForCompany(repo PrepareWriteOffRepository, companyID, lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams) (posting.JournalEntry, error) {
	line, err := repo.GetOpenLine(context.Background(), companyID, lineID)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	return prepareOpenLineWriteOff(repo, companyID, lineID, amount, params, line.Kind)
}

type PrepareWriteOffRepository interface {
	OpenLineRepository
	ConditionalOpenLinesAndDraftRepository
}

func prepareOpenLineWriteOff(repo PrepareWriteOffRepository, companyID, lineID uuid.UUID, amount financialtypes.Money, params WriteOffParams, kind LineKind) (posting.JournalEntry, error) {
	line, err := repo.GetOpenLine(context.Background(), companyID, lineID)
	if err != nil {
		return posting.JournalEntry{}, err
	}
	if line.CompanyID == uuid.Nil || (companyID != uuid.Nil && line.CompanyID != companyID) {
		return posting.JournalEntry{}, ErrCompanyMismatch
	}
	if line.Kind != kind || !validLineKind(kind) || line.Closed || line.PendingWriteOffID != uuid.Nil ||
		line.ControlAccountID == uuid.Nil || amount.Currency() != line.ResidualAmount.Currency() ||
		amount.IsNegative() || amount.Amount().IsZero() || amount.GreaterThan(line.ResidualAmount) ||
		params.JournalID == uuid.Nil || params.AdjustmentAccountID == uuid.Nil {
		if line.PendingWriteOffID != uuid.Nil {
			return posting.JournalEntry{}, ErrWriteOffPending
		}
		return posting.JournalEntry{}, ErrInvalidOpenLine
	}
	date := params.Date
	if date.IsZero() {
		date = time.Now().UTC()
	}
	zero, err := financialtypes.Zero(amount.Currency())
	if err != nil {
		return posting.JournalEntry{}, err
	}
	lines := writeOffJournalLines(line, params.AdjustmentAccountID, amount, zero)
	entryID := uuid.New()
	reference := writeOffReference(line.ID, entryID)
	entry := posting.JournalEntry{
		CompanyID: line.CompanyID, ID: entryID, JournalID: params.JournalID,
		EntryDate: date, Date: date, Status: posting.EntryDraft,
		DocumentReference: reference, Reference: params.Description,
		CreatedAt: time.Now().UTC(), Lines: lines,
	}
	if err := entry.Validate(); err != nil {
		return posting.JournalEntry{}, err
	}
	updated := cloneOpenLine(line)
	updated.PendingWriteOffID = entry.ID
	updated.PendingWriteOffAmount = amount
	updated.WriteOffAdjustmentAccountID = params.AdjustmentAccountID
	if err := repo.CompareAndSaveOpenLinesAndDraft(context.Background(), []OpenLine{line}, []OpenLine{updated}, entry); err != nil {
		return posting.JournalEntry{}, err
	}
	return entry, nil
}

// Deprecated: Use WriteOffAtomic instead.
func (l *ReceivableLedger) ConfirmWriteOff(lineID, postedEntryID uuid.UUID) error {
	return confirmOpenLineWriteOff(l.repo, l.companyID, lineID, postedEntryID)
}

// Deprecated: Use WriteOffAtomic instead.
func (l *PayableLedger) ConfirmWriteOff(lineID, postedEntryID uuid.UUID) error {
	return confirmOpenLineWriteOff(l.repo, l.companyID, lineID, postedEntryID)
}

type WriteOffRepository interface {
	PrepareWriteOffRepository
	PostedJournalEntryReader
	AtomicOpenLineWriteOffConfirmationRepository
}

// Deprecated: Use WriteOffAtomic instead.
func ConfirmWriteOffForCompany(repo WriteOffRepository, companyID, lineID, postedEntryID uuid.UUID) error {
	return confirmOpenLineWriteOff(repo, companyID, lineID, postedEntryID)
}

func confirmOpenLineWriteOff(repo WriteOffRepository, companyID, lineID, postedEntryID uuid.UUID) error {
	line, err := repo.GetOpenLine(context.Background(), companyID, lineID)
	if err != nil {
		return err
	}
	if companyID != uuid.Nil && line.CompanyID != companyID {
		return ErrCompanyMismatch
	}
	if line.PendingWriteOffID == uuid.Nil || line.PendingWriteOffID != postedEntryID ||
		line.PendingWriteOffAmount.Currency() != line.ResidualAmount.Currency() ||
		line.PendingWriteOffAmount.Amount().IsZero() || line.WriteOffAdjustmentAccountID == uuid.Nil {
		return ErrNoPendingWriteOff
	}
	entry, err := repo.GetEntryByIDForCompany(context.Background(), companyID, postedEntryID)
	if err != nil {
		return err
	}
	if entry.Status != posting.EntryPosted || entry.CompanyID != line.CompanyID ||
		entry.DocumentReference != writeOffReference(line.ID, postedEntryID) {
		return posting.ErrEntryNotPosted
	}
	zero, err := financialtypes.Zero(line.ResidualAmount.Currency())
	if err != nil {
		return err
	}
	expected := posting.JournalEntry{
		CompanyID: line.CompanyID, ID: entry.ID, EntryDate: entry.EntryDate, Date: entry.Date,
		Status: posting.EntryPosted, DocumentReference: writeOffReference(line.ID, postedEntryID),
		Lines: writeOffJournalLines(line, line.WriteOffAdjustmentAccountID, line.PendingWriteOffAmount, zero),
	}
	updated := cloneOpenLine(line)
	updated.ResidualAmount, err = updated.ResidualAmount.Subtract(line.PendingWriteOffAmount)
	if err != nil {
		return err
	}
	if updated.WrittenOffAmount.Currency() == "" {
		updated.WrittenOffAmount = zero
	}
	updated.WrittenOffAmount, err = updated.WrittenOffAmount.Add(line.PendingWriteOffAmount)
	if err != nil {
		return err
	}
	updated.Closed = updated.ResidualAmount.Amount().IsZero()
	updated.PendingWriteOffID = uuid.Nil
	updated.PendingWriteOffAmount = financialtypes.Money{}
	updated.WriteOffAdjustmentAccountID = uuid.Nil
	return repo.ConfirmOpenLineWriteOff(context.Background(), line, updated, expected)
}

func writeOffJournalLines(line OpenLine, adjustmentAccountID uuid.UUID, amount, zero financialtypes.Money) []posting.JournalEntryLine {
	adjustment := posting.JournalEntryLine{
		CompanyID: line.CompanyID, ID: uuid.New(), AccountID: adjustmentAccountID, Debit: amount, Credit: zero,
	}
	control := posting.JournalEntryLine{
		CompanyID: line.CompanyID, ID: uuid.New(), AccountID: line.ControlAccountID, Debit: zero, Credit: amount,
	}
	if line.Kind == LinePayable {
		adjustment.Debit, adjustment.Credit = zero, amount
		control.Debit, control.Credit = amount, zero
	}
	return []posting.JournalEntryLine{adjustment, control}
}

func writeOffReference(lineID, entryID uuid.UUID) string {
	return fmt.Sprintf("SUBLEDGER:WRITEOFF:%s:%s", lineID, entryID)
}
