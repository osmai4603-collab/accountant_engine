package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

// Exercise the legacy (scope-less) idempotency claim path and direct Driver
// completion. The legacy path stores an empty scope, so a second key for the
// same company deterministically hits the (company_id, scope) primary key and
// returns the 23505 conflict branch.
func TestCoverageR3DriverLegacyIdempotencyAndCompletion(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for R3 idempotency coverage: %v", err)
	}
	defer driver.Close()

	f := phase8ProvisionCompany(t, ctx, driver, "R3IDEM")
	draftID := types.NewJournalEntryID()
	if err := driver.SaveDraft(ctx, p2PostgresEntry(f, draftID, 0)); err != nil {
		t.Fatalf("SaveDraft for completion: %v", err)
	}

	const key = "r3-legacy-key"
	const payloadHash = "r3-legacy-hash"
	legacy := storage.IdempotencyRecord{
		CompanyID:   f.companyID,
		Key:         key,
		Operation:   string(storage.OperationPost),
		PayloadHash: payloadHash,
	}
	record, claimed, err := driver.Claim(ctx, legacy)
	if err != nil || !claimed {
		t.Fatalf("first legacy claim = %+v, %v, %v", record, claimed, err)
	}
	if record.Status != storage.IdempotencyStarted {
		t.Fatalf("first claim status = %q, want %q", record.Status, storage.IdempotencyStarted)
	}

	replay, claimed, err := driver.Claim(ctx, legacy)
	if err != nil || claimed {
		t.Fatalf("replayed legacy claim = %+v, %v, %v", replay, claimed, err)
	}
	if replay.Key != key || replay.PayloadHash != payloadHash {
		t.Fatalf("replayed record = %+v, want key %q and hash %q", replay, key, payloadHash)
	}

	conflicting := legacy
	conflicting.PayloadHash = "r3-different-hash"
	if _, claimed, err := driver.Claim(ctx, conflicting); !errors.Is(err, storage.ErrIdempotencyPayloadConflict) || claimed {
		t.Fatalf("payload conflict claim = %v, %v", claimed, err)
	}

	secondKey := legacy
	secondKey.Key = "r3-second-legacy-key"
	if _, claimed, err := driver.Claim(ctx, secondKey); !errors.Is(err, storage.ErrConcurrentModification) || claimed {
		t.Fatalf("duplicate scope claim = %v, %v", claimed, err)
	}

	if err := driver.Complete(ctx, f.companyID, key, payloadHash, draftID, []byte("r3-response")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	completed, found, err := driver.Lookup(ctx, f.companyID, key)
	if err != nil || !found {
		t.Fatalf("Lookup completed record = %+v, %v, %v", completed, found, err)
	}
	if completed.Status != storage.IdempotencyCompleted {
		t.Fatalf("completed status = %q, want %q", completed.Status, storage.IdempotencyCompleted)
	}
	if completed.EntryID == nil || *completed.EntryID != draftID {
		t.Fatalf("completed entry id = %v, want %v", completed.EntryID, draftID)
	}
	if string(completed.Response) != "r3-response" {
		t.Fatalf("completed response = %q", completed.Response)
	}

	if err := driver.Complete(ctx, f.companyID, "r3-missing-key", payloadHash, draftID, nil); err == nil {
		t.Fatal("expected Complete on a missing record to fail")
	}
}
