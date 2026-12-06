package memory

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

func TestCommitPostingWithMutationRollbackAndUnknownOutcomeReplay(t *testing.T) {
	driver := p2MemoryDriver(t)
	companyID, journalID, accountID := types.NewCompanyID(), types.NewJournalID(), types.NewAccountID()
	ctx := storage.WithCompanyContext(context.Background(), companyID)

	lineID := uuid.New()
	expected := json.RawMessage(mutationTestLineJSON(t, lineID, companyID, "100"))
	updated := json.RawMessage(mutationTestLineJSON(t, lineID, companyID, "60"))
	if err := driver.PutOpenLineJSON(ctx, companyID, lineID, expected); err != nil {
		t.Fatal(err)
	}
	mutation := storage.PostingMutation{
		Kind: storage.PostingMutationOpenLineWriteOff, CompanyID: companyID,
		RecordID: lineID, ExpectedData: expected, UpdatedData: updated,
	}

	rollbackErr := errors.New("fail before mutation")
	rollbackCtx := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
		if point == storage.FaultBeforePostingMutation {
			return rollbackErr
		}
		return nil
	})
	rollbackEntry := p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	rollbackKey := "writeoff-rollback"
	rollbackCommit := mutationCommit(rollbackEntry, rollbackKey)
	if _, err := driver.CommitPostingWithMutations(rollbackCtx, rollbackCommit, []storage.PostingMutation{mutation}); !errors.Is(err, rollbackErr) {
		t.Fatalf("mutation fault = %v", err)
	}
	if _, err := driver.GetEntry(ctx, companyID, rollbackEntry.ID); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("entry survived mutation rollback: %v", err)
	}
	if got, err := driver.GetOpenLineJSON(ctx, companyID, lineID); err != nil || string(got) != string(expected) {
		t.Fatalf("line after rollback = %s, %v", got, err)
	}

	posted, err := driver.CommitPostingWithMutations(ctx, rollbackCommit, []storage.PostingMutation{mutation})
	if err != nil || posted.SequenceNumber != 1 {
		t.Fatalf("post after rollback = %+v, %v", posted, err)
	}

	casLineID := uuid.New()
	casExpected := json.RawMessage(mutationTestLineJSON(t, casLineID, companyID, "70"))
	if err := driver.PutOpenLineJSON(ctx, companyID, casLineID, casExpected); err != nil {
		t.Fatal(err)
	}
	casEntry := p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	casCommit := mutationCommit(casEntry, "writeoff-cas-conflict")
	staleMutation := storage.PostingMutation{
		Kind: storage.PostingMutationOpenLineWriteOff, CompanyID: companyID, RecordID: casLineID,
		ExpectedData: json.RawMessage(mutationTestLineJSON(t, casLineID, companyID, "71")), UpdatedData: json.RawMessage(mutationTestLineJSON(t, casLineID, companyID, "20")),
	}
	if _, err := driver.CommitPostingWithMutations(ctx, casCommit, []storage.PostingMutation{staleMutation}); !errors.Is(err, storage.ErrConcurrentModification) {
		t.Fatalf("stale CAS mutation = %v", err)
	}
	if _, err := driver.GetEntry(ctx, companyID, casEntry.ID); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("CAS conflict left an entry behind: %v", err)
	}
	if got, err := driver.GetOpenLineJSON(ctx, companyID, casLineID); err != nil || string(got) != string(casExpected) {
		t.Fatalf("CAS conflict changed the line = %s, %v", got, err)
	}

	line2ID := uuid.New()
	expected2 := json.RawMessage(mutationTestLineJSON(t, line2ID, companyID, "50"))
	updated2 := json.RawMessage(mutationTestLineJSON(t, line2ID, companyID, "25"))
	if err := driver.PutOpenLineJSON(ctx, companyID, line2ID, expected2); err != nil {
		t.Fatal(err)
	}
	mutation2 := storage.PostingMutation{
		Kind: storage.PostingMutationOpenLineWriteOff, CompanyID: companyID,
		RecordID: line2ID, ExpectedData: expected2, UpdatedData: updated2,
	}
	afterErr := errors.New("response lost after commit")
	afterCtx := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
		if point == storage.FaultAfterCommit {
			return afterErr
		}
		return nil
	})
	afterEntry := p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	afterCommit := mutationCommit(afterEntry, "writeoff-after-commit")
	if _, err := driver.CommitPostingWithMutations(afterCtx, afterCommit, []storage.PostingMutation{mutation2}); !errors.Is(err, afterErr) {
		t.Fatalf("after-commit fault = %v", err)
	}
	gotLine, err := driver.GetOpenLineJSON(ctx, companyID, line2ID)
	if err != nil || string(gotLine) != string(updated2) {
		t.Fatalf("line after committed unknown outcome = %s, %v", gotLine, err)
	}
	replayed, err := driver.CommitPostingWithMutations(ctx, afterCommit, []storage.PostingMutation{mutation2})
	if err != nil || replayed.ID != afterEntry.ID || replayed.SequenceNumber != 2 {
		t.Fatalf("unknown-outcome replay = %+v, %v", replayed, err)
	}
	if gotLine, err = driver.GetOpenLineJSON(ctx, companyID, line2ID); err != nil || string(gotLine) != string(updated2) {
		t.Fatalf("line changed during replay = %s, %v", gotLine, err)
	}
}

func TestCommitPostingWithOpenLineCreateAndFixedAssetUpdate(t *testing.T) {
	driver := p2MemoryDriver(t)
	companyID, journalID, accountID := types.NewCompanyID(), types.NewJournalID(), types.NewAccountID()
	ctx := storage.WithCompanyContext(context.Background(), companyID)

	lineID := uuid.New()
	partnerID, controlAccountID := uuid.New(), uuid.New()
	lineData, _ := json.Marshal(struct {
		ID               uuid.UUID
		CompanyID        uuid.UUID
		PartnerID        *uuid.UUID
		ControlAccountID uuid.UUID
		Kind             string
	}{lineID, uuid.UUID(companyID), &partnerID, controlAccountID, "receivable"})
	create := storage.PostingMutation{Kind: storage.PostingMutationOpenLineCreate, CompanyID: companyID, RecordID: lineID,
		ControlAccountID: types.AccountID(controlAccountID), PartnerID: (*types.PartnerID)(&partnerID), UpdatedData: lineData}
	entry := p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	posted, err := driver.CommitPostingWithMutations(ctx, mutationCommit(entry, "open-line-create"), []storage.PostingMutation{create})
	if err != nil || posted.Status != journal.EntryPosted {
		t.Fatalf("create open line: %+v %v", posted, err)
	}
	if got, err := driver.GetOpenLineJSON(ctx, companyID, lineID); err != nil || !equalJSON(got, lineData) {
		t.Fatalf("created open line = %s, %v", got, err)
	}

	assetID := uuid.New()
	assetExpected := json.RawMessage(mutationTestAssetJSON(t, assetID, companyID, "1000"))
	assetUpdated := json.RawMessage(mutationTestAssetJSON(t, assetID, companyID, "900"))
	if err := driver.PutFixedAssetJSON(ctx, companyID, assetID, assetExpected); err != nil {
		t.Fatal(err)
	}
	update := storage.PostingMutation{Kind: storage.PostingMutationFixedAssetUpdate, CompanyID: companyID, RecordID: assetID, ExpectedData: assetExpected, UpdatedData: assetUpdated}
	rollbackErr := errors.New("audit failure after asset update")
	rollbackCtx := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
		if point == storage.FaultBeforeAudit {
			return rollbackErr
		}
		return nil
	})
	assetEntry := p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	if _, err := driver.CommitPostingWithMutations(rollbackCtx, mutationCommit(assetEntry, "asset-rollback"), []storage.PostingMutation{update}); !errors.Is(err, rollbackErr) {
		t.Fatalf("asset rollback error = %v", err)
	}
	if got, err := driver.GetFixedAssetJSON(ctx, companyID, assetID); err != nil || !equalJSON(got, assetExpected) {
		t.Fatalf("asset after rollback = %s, %v", got, err)
	}

	assetEntry = p2MemoryEntry(companyID, journalID, accountID, types.NewJournalEntryID())
	if _, err := driver.CommitPostingWithMutations(ctx, mutationCommit(assetEntry, "asset-update"), []storage.PostingMutation{update}); err != nil {
		t.Fatalf("asset update: %v", err)
	}
	if got, err := driver.GetFixedAssetJSON(ctx, companyID, assetID); err != nil || !equalJSON(got, assetUpdated) {
		t.Fatalf("updated asset = %s, %v", got, err)
	}
}

func mutationTestLineJSON(t *testing.T, id uuid.UUID, companyID types.CompanyID, residual string) []byte {
	t.Helper()
	data, err := json.Marshal(struct {
		ID        uuid.UUID
		CompanyID uuid.UUID
		Residual  string
	}{id, uuid.UUID(companyID), residual})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mutationTestAssetJSON(t *testing.T, id uuid.UUID, companyID types.CompanyID, bookValue string) []byte {
	t.Helper()
	data, err := json.Marshal(struct {
		ID        uuid.UUID
		CompanyID uuid.UUID
		BookValue string
	}{id, uuid.UUID(companyID), bookValue})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mutationCommit(entry journal.JournalEntry, key string) storage.PostingCommit {
	return storage.PostingCommit{
		Entry:     entry,
		Operation: storage.OperationPost,
		Idempotency: &storage.PostingIdempotency{
			Key: key, Scope: "company=" + entry.CompanyID.String() + "|operation=post|key=" + key,
			PayloadHash: "sha256:" + key,
		},
	}
}
