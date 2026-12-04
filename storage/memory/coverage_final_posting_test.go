package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

func TestCoverageFinalDraftAndCancellationErrors(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	cfRequireErr(t, "SaveDraft zero id", d.SaveDraft(ctx, journal.JournalEntry{CompanyID: f.companyID, JournalID: f.journalID}))
	cfRequireErr(t, "SaveDraft zero company", d.SaveDraft(ctx, journal.JournalEntry{ID: types.NewJournalEntryID(), JournalID: f.journalID}))
	cfRequireErr(t, "SaveDraft zero journal", d.SaveDraft(ctx, journal.JournalEntry{ID: types.NewJournalEntryID(), CompanyID: f.companyID}))

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.SaveDraft(ctx, p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only SaveDraft = %v", err)
	}
	if _, err := ro.NextSequence(ctx, f.companyID, f.journalID); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only NextSequence = %v", err)
	}
	if err := ro.CancelDraft(ctx, p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CancelDraft = %v", err)
	}

	posted := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: posted, Operation: storage.OperationPost}); err != nil {
		t.Fatalf("post entry: %v", err)
	}
	cfRequireErr(t, "SaveDraft of posted entry", d.SaveDraft(ctx, posted))

	cfRequireErr(t, "CancelDraft zero id", d.CancelDraft(ctx, journal.JournalEntry{CompanyID: f.companyID}))
	cfRequireErr(t, "CancelDraft zero company", d.CancelDraft(ctx, journal.JournalEntry{ID: types.NewJournalEntryID()}))
	if err := d.CancelDraft(ctx, p2MemoryEntry(types.NewCompanyID(), f.journalID, f.accountID, types.NewJournalEntryID())); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("CancelDraft missing company map = %v", err)
	}
	if err := d.CancelDraft(ctx, p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("CancelDraft missing entry = %v", err)
	}
	if err := d.CancelDraft(ctx, posted); !errors.Is(err, types.ErrCannotModifyPostedMove) {
		t.Fatalf("CancelDraft of posted entry = %v", err)
	}

	draft := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	if err := d.SaveDraft(ctx, draft); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	if err := d.CancelDraft(ctx, draft); err != nil {
		t.Fatalf("CancelDraft draft: %v", err)
	}
	if got, err := d.GetEntry(ctx, f.companyID, draft.ID); err != nil || got.Status != journal.EntryCancelled {
		t.Fatalf("cancelled entry = %+v, %v", got, err)
	}
}

func cfIdempotencyKey(ctx context.Context, companyID types.CompanyID, idem *storage.PostingIdempotency) idempotencyKey {
	return idempotencyKey{
		companyID: companyID,
		key:       ledgerScopedIdempotencyKey(ctx, idem.Key),
		scope:     idem.Scope,
	}
}

func TestCoverageFinalCommitValidationAndReplayBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	badScope := &storage.PostingIdempotency{Key: "bad-scope", Scope: "not-canonical", PayloadHash: "h"}
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry:       p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation:   storage.OperationPost,
		Idempotency: badScope,
	}); !errors.Is(err, storage.ErrScopeViolation) {
		t.Fatalf("CommitPosting scope mismatch = %v", err)
	}

	if _, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:     journal.JournalEntry{},
		Operation: storage.OperationPost,
	}); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("commitPostingLocked invalid entry = %v", err)
	}
	if _, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:       p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation:   storage.OperationPost,
		Idempotency: &storage.PostingIdempotency{Key: "k"},
	}); err == nil {
		t.Fatal("commitPostingLocked should reject an incomplete idempotency descriptor")
	}

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if _, err := ro.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:     p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation: storage.OperationPost,
	}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only commitPostingLocked = %v", err)
	}

	// Payload conflict against a pre-seeded claim.
	conflictKey := &storage.PostingIdempotency{Key: "cf-conflict", Scope: p2Scope(f.companyID, storage.OperationPost, "cf-conflict"), PayloadHash: "new"}
	d.idempotency[cfIdempotencyKey(ctx, f.companyID, conflictKey)] = storage.IdempotencyRecord{
		CompanyID: f.companyID, Key: conflictKey.Key, Scope: conflictKey.Scope,
		PayloadHash: "old", Status: storage.IdempotencyStarted,
	}
	if _, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:       p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation:   storage.OperationPost,
		Idempotency: conflictKey,
	}); !errors.Is(err, storage.ErrIdempotencyPayloadConflict) {
		t.Fatalf("payload conflict = %v", err)
	}

	// A finished claim replays the stored entry instead of posting a new one.
	storedID := types.NewJournalEntryID()
	stored := p2MemoryEntry(f.companyID, f.journalID, f.accountID, storedID)
	if err := d.SaveDraft(ctx, stored); err != nil {
		t.Fatalf("seed replay entry: %v", err)
	}
	completedKey := &storage.PostingIdempotency{Key: "cf-completed", Scope: p2Scope(f.companyID, storage.OperationPost, "cf-completed"), PayloadHash: "h"}
	d.idempotency[cfIdempotencyKey(ctx, f.companyID, completedKey)] = storage.IdempotencyRecord{
		CompanyID: f.companyID, Key: completedKey.Key, Scope: completedKey.Scope,
		PayloadHash: "h", Status: storage.IdempotencyCompleted, EntryID: &storedID,
	}
	newEntry := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	replayed, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry: newEntry, Operation: storage.OperationPost, Idempotency: completedKey,
	})
	if err != nil || replayed.ID != storedID {
		t.Fatalf("replay = %+v, %v", replayed, err)
	}
	if _, err := d.GetEntry(ctx, f.companyID, newEntry.ID); err == nil {
		t.Fatal("replay posted a new entry")
	}

	// A completed claim whose entry vanished is an atomicity violation.
	missingID := types.NewJournalEntryID()
	missingKey := &storage.PostingIdempotency{Key: "cf-missing", Scope: p2Scope(f.companyID, storage.OperationPost, "cf-missing"), PayloadHash: "h"}
	d.idempotency[cfIdempotencyKey(ctx, f.companyID, missingKey)] = storage.IdempotencyRecord{
		CompanyID: f.companyID, Key: missingKey.Key, Scope: missingKey.Scope,
		PayloadHash: "h", Status: storage.IdempotencyCompleted, EntryID: &missingID,
	}
	if _, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:       p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation:   storage.OperationPost,
		Idempotency: missingKey,
	}); !errors.Is(err, storage.ErrAtomicCommitFailed) {
		t.Fatalf("missing replay entry = %v", err)
	}

	// An in-progress claim cannot be reused.
	startedKey := &storage.PostingIdempotency{Key: "cf-started", Scope: p2Scope(f.companyID, storage.OperationPost, "cf-started"), PayloadHash: "h"}
	d.idempotency[cfIdempotencyKey(ctx, f.companyID, startedKey)] = storage.IdempotencyRecord{
		CompanyID: f.companyID, Key: startedKey.Key, Scope: startedKey.Scope,
		PayloadHash: "h", Status: storage.IdempotencyStarted,
	}
	if _, err := d.commitPostingLocked(ctx, storage.PostingCommit{
		Entry:       p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation:   storage.OperationPost,
		Idempotency: startedKey,
	}); !errors.Is(err, storage.ErrIdempotencyInProgress) {
		t.Fatalf("in-progress claim = %v", err)
	}
}

func TestCoverageFinalReversalBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	rev := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: rev, Operation: storage.OperationReverse, ActorID: "cf"}); err == nil {
		t.Fatal("reversal without an original id should fail")
	}
	unknownID := types.NewJournalEntryID()
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry:     p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation: storage.OperationReverse, OriginalEntryID: &unknownID, ActorID: "cf",
	}); err == nil {
		t.Fatal("reversal of an unknown original should fail")
	}

	draftOriginal := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	if err := d.SaveDraft(ctx, draftOriginal); err != nil {
		t.Fatalf("seed draft original: %v", err)
	}
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry:     p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation: storage.OperationReverse, OriginalEntryID: &draftOriginal.ID, ActorID: "cf",
	}); err == nil {
		t.Fatal("reversal of a draft original should fail")
	}

	original := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	posted, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: original, Operation: storage.OperationPost, ActorID: "cf"})
	if err != nil {
		t.Fatalf("post original: %v", err)
	}
	reversalEntry := p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID())
	reversalEntry.EffectiveDate = time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	reversal, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry: reversalEntry, Operation: storage.OperationReverse, OriginalEntryID: &posted.ID, ActorID: "cf",
	})
	if err != nil {
		t.Fatalf("reverse original: %v", err)
	}
	if reversal.Classification != journal.EntryClassReversing || reversal.ReversalOfID == nil || *reversal.ReversalOfID != posted.ID {
		t.Fatalf("reversal link = %+v", reversal)
	}
	storedOriginal, err := d.GetEntry(ctx, f.companyID, posted.ID)
	if err != nil || storedOriginal.Status != journal.EntryReversed || storedOriginal.ReversedByID == nil || *storedOriginal.ReversedByID != reversal.ID {
		t.Fatalf("reversed original = %+v, %v", storedOriginal, err)
	}
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry:     p2MemoryEntry(f.companyID, f.journalID, f.accountID, types.NewJournalEntryID()),
		Operation: storage.OperationReverse, OriginalEntryID: &posted.ID, ActorID: "cf",
	}); !errors.Is(err, storage.ErrEntryAlreadyReversed) {
		t.Fatalf("double reversal = %v", err)
	}

	// A non-draft entry cannot be overwritten by a regular posting.
	if _, err := d.CommitPosting(ctx, storage.PostingCommit{
		Entry: posted, Operation: storage.OperationPost, ActorID: "cf",
	}); err == nil {
		t.Fatal("posting over a reversed entry should fail")
	}
}
