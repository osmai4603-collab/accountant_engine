package contract_parity

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

// TestP204TimeoutBeforeCommitRollsBackAndRetryIsSafe verifies that a timeout
// at the final pre-commit boundary leaves no accounting or idempotency effect,
// and that the same request can then be retried successfully.
func TestP204TimeoutBeforeCommitRollsBackAndRetryIsSafe(t *testing.T) {
	ForEachStorageAdapter(t, "P204TimeoutBeforeCommitRetry", func(t *testing.T, h *StorageAdapterHarness, f UnifiedFixture) {
		ctx := context.Background()
		commit := phase7PostingCommit(f, "p2-04-timeout", "hash-p2-04-timeout")

		timedOut := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
			if point == storage.FaultBeforeCommit {
				return context.DeadlineExceeded
			}
			return nil
		})
		if _, err := h.Ports.Posting.CommitPosting(timedOut, commit); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("timed out commit error = %v, want context deadline exceeded", err)
		}
		if _, err := h.Ports.Entries.GetEntry(ctx, f.Company.ID, commit.Entry.ID); !errors.Is(err, storage.ErrEntryNotFound) {
			t.Fatalf("entry after timeout = %v, want no persisted entry", err)
		}
		phase7RequireBalance(t, ctx, h, f, "0")
		lookup := phase7RequireLookup(t, h)
		if record, found, err := lookup.Lookup(ctx, f.Company.ID, commit.Idempotency.Key); err != nil || found {
			t.Fatalf("idempotency record after timeout: found=%t record=%+v err=%v", found, record, err)
		}

		retried, err := h.Ports.Posting.CommitPosting(ctx, commit)
		if err != nil {
			t.Fatalf("retry after timeout: %v", err)
		}
		if retried.Status != journal.EntryPosted {
			t.Fatalf("retry status = %q, want posted", retried.Status)
		}
		phase7RequireBalance(t, ctx, h, f, "100")
	})
}

// TestP204ConnectionLossAfterCommitIsResolvedByIdempotency models a lost
// response after durable commit. The client sees a connection error, retries
// with the same idempotency contract, and receives the original result once.
func TestP204ConnectionLossAfterCommitIsResolvedByIdempotency(t *testing.T) {
	ForEachStorageAdapter(t, "P204ConnectionLossReplay", func(t *testing.T, h *StorageAdapterHarness, f UnifiedFixture) {
		ctx := context.Background()
		commit := phase7PostingCommit(f, "p2-04-connection-loss", "hash-p2-04-connection-loss")
		connectionErr := &net.OpError{Op: "write", Net: "tcp", Err: net.ErrClosed}
		lostResponse := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
			if point == storage.FaultAfterCommit {
				return connectionErr
			}
			return nil
		})
		if _, err := h.Ports.Posting.CommitPosting(lostResponse, commit); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("first commit error = %v, want simulated connection loss", err)
		}

		replayed, err := h.Ports.Posting.CommitPosting(ctx, commit)
		if err != nil {
			t.Fatalf("retry after lost response: %v", err)
		}
		if replayed.ID != commit.Entry.ID {
			t.Fatalf("replay entry id = %s, want original %s", replayed.ID, commit.Entry.ID)
		}
		phase7RequireBalance(t, ctx, h, f, "100")
		lookup := phase7RequireLookup(t, h)
		record, found, err := lookup.Lookup(ctx, f.Company.ID, commit.Idempotency.Key)
		if err != nil || !found {
			t.Fatalf("lookup after lost response: found=%t err=%v", found, err)
		}
		if record.Status != storage.IdempotencyCompleted || record.EntryID == nil || *record.EntryID != commit.Entry.ID {
			t.Fatalf("idempotency record after replay = %+v", record)
		}
	})
}
