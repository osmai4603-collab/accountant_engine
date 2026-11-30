package contract_parity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/storage"
)

const p204OrderedLockSalt int64 = 0x5048415345

func p204HoldPostingLocks(t *testing.T, ctx context.Context, pool *pgxpool.Pool, commit storage.PostingCommit) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin lock-holder transaction: %v", err)
	}
	for _, target := range storage.PostingLockTargets(commit) {
		if err := target.Validate(); err != nil {
			_ = tx.Rollback(context.Background())
			t.Fatalf("invalid posting lock target: %v", err)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, $2))`, target.Canonical(), p204OrderedLockSalt); err != nil {
			_ = tx.Rollback(context.Background())
			t.Fatalf("hold posting lock %s: %v", target.Canonical(), err)
		}
	}
	return tx
}

func TestP204RealPostgresLockTimeoutRollsBackAndRetryIsSafe(t *testing.T) {
	f := NewUnifiedFixture()
	h := NewPostgresStorageHarness(t, f)
	defer h.Cleanup()
	if h.PostgresPool == nil {
		t.Fatal("PostgreSQL pool was not exposed to the failure test")
	}

	commit := phase7PostingCommit(f, "p2-04-real-timeout", "hash-p2-04-real-timeout")
	blocker := p204HoldPostingLocks(t, context.Background(), h.PostgresPool, commit)
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	started := time.Now()
	_, postErr := h.Ports.Posting.CommitPosting(ctx, commit)
	elapsed := time.Since(started)
	cancel()
	if rollbackErr := blocker.Rollback(context.Background()); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
		t.Fatalf("release timeout blocker: %v", rollbackErr)
	}
	if !errors.Is(postErr, context.DeadlineExceeded) {
		t.Fatalf("posting lock timeout error = %v, want context deadline exceeded", postErr)
	}
	if elapsed < 200*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("posting timeout elapsed %s, expected the configured 250ms deadline", elapsed)
	}
	if _, err := h.Ports.Entries.GetEntry(context.Background(), f.Company.ID, commit.Entry.ID); !errors.Is(err, storage.ErrEntryNotFound) {
		t.Fatalf("entry after real timeout = %v, want no persisted entry", err)
	}
	phase7RequireBalance(t, context.Background(), h, f, "0")
	lookup := phase7RequireLookup(t, h)
	if record, found, err := lookup.Lookup(context.Background(), f.Company.ID, commit.Idempotency.Key); err != nil || found {
		t.Fatalf("idempotency after real timeout: found=%t record=%+v err=%v", found, record, err)
	}

	posted, err := h.Ports.Posting.CommitPosting(context.Background(), commit)
	if err != nil {
		t.Fatalf("retry after real lock timeout: %v", err)
	}
	if posted.ID != commit.Entry.ID {
		t.Fatalf("retry ID=%s, want %s", posted.ID, commit.Entry.ID)
	}
	phase7RequireBalance(t, context.Background(), h, f, "100")
}

func TestP204RealPostgresConnectionTerminationIsRetrySafe(t *testing.T) {
	f := NewUnifiedFixture()
	h := NewPostgresStorageHarness(t, f)
	defer h.Cleanup()
	if h.PostgresPool == nil {
		t.Fatal("PostgreSQL pool was not exposed to the failure test")
	}

	commit := phase7PostingCommit(f, "p2-04-real-disconnect", "hash-p2-04-real-disconnect")
	blocker := p204HoldPostingLocks(t, context.Background(), h.PostgresPool, commit)
	result := make(chan error, 1)
	postCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	go func() {
		_, err := h.Ports.Posting.CommitPosting(postCtx, commit)
		result <- err
	}()

	applicationName := h.PostgresPool.Config().ConnConfig.RuntimeParams["application_name"]
	queryCtx, queryCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer queryCancel()
	var backendPID int
	for backendPID == 0 {
		select {
		case err := <-result:
			_ = blocker.Rollback(context.Background())
			t.Fatalf("posting returned before connection termination: %v", err)
		case <-queryCtx.Done():
			_ = blocker.Rollback(context.Background())
			t.Fatalf("timed out waiting for posting session to block on its PostgreSQL advisory lock: %v", queryCtx.Err())
		default:
		}
		err := h.PostgresPool.QueryRow(queryCtx, `SELECT pid FROM pg_stat_activity
			WHERE application_name=$1 AND pid <> pg_backend_pid()
			  AND wait_event_type='Lock' AND query LIKE '%lock:ordered-uow%'
			ORDER BY query_start LIMIT 1`, applicationName).Scan(&backendPID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			_ = blocker.Rollback(context.Background())
			t.Fatalf("locate blocked posting backend: %v", err)
		}
		if backendPID == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}

	var terminated bool
	if err := h.PostgresPool.QueryRow(context.Background(), `SELECT pg_terminate_backend($1)`, backendPID).Scan(&terminated); err != nil {
		_ = blocker.Rollback(context.Background())
		t.Fatalf("terminate the blocked posting backend %d: %v", backendPID, err)
	}
	if !terminated {
		_ = blocker.Rollback(context.Background())
		t.Fatalf("PostgreSQL did not terminate blocked posting backend %d", backendPID)
	}
	postErr := <-result
	if postErr == nil {
		_ = blocker.Rollback(context.Background())
		t.Fatal("posting unexpectedly succeeded after PostgreSQL terminated its connection")
	}
	if !strings.Contains(strings.ToLower(postErr.Error()), "terminat") && !strings.Contains(strings.ToLower(postErr.Error()), "connection") {
		t.Fatalf("backend termination returned an unexpected error: %v", postErr)
	}
	if rollbackErr := blocker.Rollback(context.Background()); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
		t.Fatalf("release connection-test blocker: %v", rollbackErr)
	}

	if _, err := h.Ports.Entries.GetEntry(context.Background(), f.Company.ID, commit.Entry.ID); !errors.Is(err, storage.ErrEntryNotFound) {
		t.Fatalf("entry after terminated connection = %v, want no persisted entry", err)
	}
	phase7RequireBalance(t, context.Background(), h, f, "0")
	lookup := phase7RequireLookup(t, h)
	if record, found, err := lookup.Lookup(context.Background(), f.Company.ID, commit.Idempotency.Key); err != nil || found {
		t.Fatalf("idempotency after terminated connection: found=%t record=%+v err=%v", found, record, err)
	}

	posted, err := h.Ports.Posting.CommitPosting(context.Background(), commit)
	if err != nil {
		t.Fatalf("retry after PostgreSQL terminated the connection: %v", err)
	}
	if posted.ID != commit.Entry.ID {
		t.Fatalf("retry ID=%s, want %s", posted.ID, commit.Entry.ID)
	}
	phase7RequireBalance(t, context.Background(), h, f, "100")
	var postedCount int
	if err := h.PostgresPool.QueryRow(context.Background(), `SELECT count(*) FROM account_moves WHERE company_id=$1 AND id=$2 AND status='posted'`, f.Company.ID, commit.Entry.ID).Scan(&postedCount); err != nil {
		t.Fatal(err)
	}
	if postedCount != 1 {
		t.Fatalf("posted rows after retry=%d, want exactly one", postedCount)
	}
	t.Logf("PostgreSQL backend %d was terminated during lock wait; same-key retry posted once", backendPID)
}
