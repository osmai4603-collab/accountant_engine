package subledgers

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	kerneljournal "github.com/osmai4603-collab/accountant_engine/internal/kernel/journal"
	kernelposting "github.com/osmai4603-collab/accountant_engine/internal/kernel/posting"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	postingcompat "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
	"github.com/shopspring/decimal"
)

// SubledgerPostingService is the kernel posting capability used by subledgers.
// It resolves retries before mutable reads and commits typed row mutations with
// the posted entry through the SDK's storage adapter.
type SubledgerPostingService interface {
	LookupSubledgerPosting(context.Context, financialtypes.CompanyID, kernelposting.PostOptions) (kerneljournal.JournalEntry, bool, error)
	PostSubledgerEntry(context.Context, kerneljournal.JournalEntry, kernelposting.PostOptions) (kerneljournal.JournalEntry, error)
}

func subledgerPostOptions(actorID, key, reason string, intent []byte) kernelposting.PostOptions {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		actorID = "system"
	}
	return kernelposting.PostOptions{
		ActorID: actorID, Reason: reason, IdempotencyKey: strings.TrimSpace(key),
		CallerPayload: append(json.RawMessage(nil), intent...),
	}
}

func lookupSubledgerReplay(ctx context.Context, poster SubledgerPostingService, companyID uuid.UUID, opts kernelposting.PostOptions) (postingcompat.JournalEntry, bool, error) {
	if poster == nil {
		return postingcompat.JournalEntry{}, false, ErrAtomicSubledgerPostingRequired
	}
	if companyID == uuid.Nil {
		return postingcompat.JournalEntry{}, false, ErrCompanyScopeRequired
	}
	replay, found, err := poster.LookupSubledgerPosting(ctx, financialtypes.CompanyID(companyID), opts)
	if err != nil || !found {
		return postingcompat.JournalEntry{}, found, err
	}
	return compatibilityEntryFromKernel(replay), true, nil
}

func postSubledgerEntry(ctx context.Context, poster SubledgerPostingService, entry postingcompat.JournalEntry, opts kernelposting.PostOptions, mutation *kernelposting.AtomicPostingMutation) (postingcompat.JournalEntry, error) {
	if poster == nil {
		return postingcompat.JournalEntry{}, ErrAtomicSubledgerPostingRequired
	}
	kernelEntry := kernelEntryFromCompatibility(entry)
	opts.Mutation = mutation
	posted, err := poster.PostSubledgerEntry(ctx, kernelEntry, opts)
	if err != nil {
		return postingcompat.JournalEntry{}, err
	}
	return compatibilityEntryFromKernel(posted), nil
}

func kernelEntryFromCompatibility(entry postingcompat.JournalEntry) kerneljournal.JournalEntry {
	effectiveDate := entry.EntryDate
	if effectiveDate.IsZero() {
		effectiveDate = entry.Date
	}
	transactionCurrency := entry.TransactionCurrency
	if transactionCurrency == "" && len(entry.Lines) > 0 {
		transactionCurrency = entry.Lines[0].TransactionCurrency
		if transactionCurrency == "" {
			transactionCurrency = entry.Lines[0].AmountCurrency.Currency()
		}
	}
	rate := entry.ExchangeRate
	if rate.IsZero() {
		rate = decimal.NewFromInt(1)
	}
	classification := kerneljournal.EntryClassification(entry.Classification)
	if classification == "" {
		classification = kerneljournal.EntryClassRegular
	}
	return kerneljournal.JournalEntry{
		ID: financialtypes.JournalEntryID(entry.ID), CompanyID: financialtypes.CompanyID(entry.CompanyID),
		JournalID: financialtypes.JournalID(entry.JournalID), FiscalPeriodID: financialtypes.FiscalPeriodID(entry.PeriodID),
		SequenceNumber: entry.SequenceNumber, LegalNumber: entry.LegalNumber,
		Status: kerneljournal.EntryStatus(entry.Status), Classification: classification,
		AdjustingEntryType: kerneljournal.AdjustingEntryType(entry.AdjustingEntryType),
		AdjustmentReason:   entry.AdjustmentReason, TargetPeriodNumber: entry.TargetPeriodNumber,
		AdjustmentAuthorized: entry.AdjustmentAuthorized, AdjustmentApprovalReference: entry.AdjustmentApprovalReference,
		ApprovedBy: entry.ApprovedBy, ApprovedAt: cloneTimePointer(entry.ApprovedAt),
		EffectiveDate: effectiveDate, PostingDate: entry.PostingDate, Description: entry.Reference,
		SourceModule: entry.SourceModule, ReferenceID: entry.DocumentReference,
		TransactionCurrency: transactionCurrency, ExchangeRate: rate, CreatedBy: entry.CreatedBy,
		CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt, PostedBy: entry.PostedBy, PostedAt: entry.PostedAt,
		ReversalReason: entry.ReversalReason, Lines: toKernelWriteOffLines(entry.Lines),
	}
}

func fixedAssetPostingMutation(expected, updated FixedAsset) (*kernelposting.AtomicPostingMutation, error) {
	expectedData, err := json.Marshal(expected)
	if err != nil {
		return nil, err
	}
	updatedData, err := json.Marshal(updated)
	if err != nil {
		return nil, err
	}
	return &kernelposting.AtomicPostingMutation{
		Kind:      kernelposting.AtomicMutationFixedAssetUpdate,
		CompanyID: financialtypes.CompanyID(expected.CompanyID), RecordID: expected.ID,
		ExpectedData: expectedData, UpdatedData: updatedData,
	}, nil
}

func compatibilityEntryFromKernel(entry kerneljournal.JournalEntry) postingcompat.JournalEntry {
	return postingcompat.JournalEntry{
		ID: uuid.UUID(entry.ID), CompanyID: uuid.UUID(entry.CompanyID), JournalID: uuid.UUID(entry.JournalID),
		PeriodID: uuid.UUID(entry.FiscalPeriodID), SequenceNumber: entry.SequenceNumber, LegalNumber: entry.LegalNumber,
		EntryDate: entry.EffectiveDate, Date: entry.EffectiveDate, PostingDate: entry.PostingDate,
		Status: postingcompat.EntryStatus(entry.Status), SourceModule: entry.SourceModule,
		DocumentReference: entry.ReferenceID, Reference: entry.Description,
		TransactionCurrency: entry.TransactionCurrency, ExchangeRate: entry.ExchangeRate,
		CreatedBy: entry.CreatedBy, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		PostedBy: entry.PostedBy, PostedAt: entry.PostedAt, TargetPeriodNumber: entry.TargetPeriodNumber,
		AdjustingEntryType: postingcompat.AdjustingEntryType(entry.AdjustingEntryType),
		AdjustmentReason:   entry.AdjustmentReason, Classification: postingcompat.EntryClassification(entry.Classification),
		AdjustmentAuthorized: entry.AdjustmentAuthorized, AdjustmentApprovalReference: entry.AdjustmentApprovalReference,
		ApprovedBy: entry.ApprovedBy, ApprovedAt: cloneTimePointer(entry.ApprovedAt),
		ReversalReason: entry.ReversalReason, Lines: compatibilityLinesFromKernel(entry),
	}
}

func cloneTimePointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	clone := value.UTC()
	return &clone
}

func compatibilityLinesFromKernel(entry kerneljournal.JournalEntry) []postingcompat.JournalEntryLine {
	lines := make([]postingcompat.JournalEntryLine, len(entry.Lines))
	for i, line := range entry.Lines {
		converted := postingcompat.JournalEntryLine{
			CompanyID: uuid.UUID(entry.CompanyID), ID: uuid.UUID(line.ID), AccountID: uuid.UUID(line.AccountID),
			MatchingNumber: line.MatchingNumber, ReconciledAmount: line.ReconciledAmount,
			TransactionAmount: line.TransactionAmount, TransactionCurrency: line.TransactionCurrency,
			ExchangeRate: line.ExchangeRate, FunctionalDebit: line.FunctionalDebit,
			FunctionalCredit: line.FunctionalCredit, AmountCurrency: line.TransactionAmount,
		}
		if line.PartnerID != nil {
			id := uuid.UUID(*line.PartnerID)
			converted.PartnerID = &id
		}
		if line.CostCenterID != nil {
			id := uuid.UUID(*line.CostCenterID)
			converted.CostCenterID = &id
		}
		if line.ProjectID != nil {
			id := uuid.UUID(*line.ProjectID)
			converted.ProjectID = &id
		}
		if line.SegmentID != nil {
			id := uuid.UUID(*line.SegmentID)
			converted.SegmentID = &id
		}
		if line.BusinessUnitID != nil {
			id := uuid.UUID(*line.BusinessUnitID)
			converted.BusinessUnitID = &id
		}
		if !line.FunctionalDebit.Amount().IsZero() {
			converted.Debit = line.TransactionAmount
		} else {
			converted.Credit = line.TransactionAmount
		}
		lines[i] = converted
	}
	return lines
}

func stableSubledgerKey(kind string, id uuid.UUID, at time.Time) string {
	return "subledger:" + kind + ":" + id.String() + ":" + at.UTC().Format(time.RFC3339Nano)
}
