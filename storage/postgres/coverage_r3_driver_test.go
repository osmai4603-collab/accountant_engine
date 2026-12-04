package postgres_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

// NewDriver validates migration checksums, so point it at a freshly migrated
// isolated schema instead of the shared public schema.
func r3DSNWithSearchPath(baseDSN, schema string) (string, error) {
	parsed, err := url.Parse(baseDSN)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// Exercise the direct Driver ports that previously only ran through the
// unit-of-work accessors: CancelDraft and NextSequence.
func TestCoverageR3DriverDraftAndSequence(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for R3 driver coverage: %v", err)
	}
	defer driver.Close()

	f := phase8ProvisionCompany(t, ctx, driver, "R3DRV")
	draftID := types.NewJournalEntryID()
	draft := p2PostgresEntry(f, draftID, 0)
	if err := driver.SaveDraft(ctx, draft); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	if err := driver.CancelDraft(ctx, draft); err != nil {
		t.Fatalf("CancelDraft: %v", err)
	}
	got, err := driver.GetEntry(ctx, f.companyID, draftID)
	if err != nil || got.Status != journal.EntryCancelled {
		t.Fatalf("cancelled entry = %+v, %v", got, err)
	}

	if err := driver.CancelDraft(ctx, journal.JournalEntry{}); err == nil {
		t.Fatal("expected direct CancelDraft without a company to fail")
	}
	if err := driver.CancelDraft(ctx, p2PostgresEntry(f, types.NewJournalEntryID(), 0)); !errors.Is(err, postgres.ErrEntryNotFound) {
		t.Fatalf("cancel missing entry = %v", err)
	}

	first, err := driver.NextSequence(ctx, f.companyID, f.journalID)
	if err != nil || first != 1 {
		t.Fatalf("first NextSequence = %d, %v", first, err)
	}
	second, err := driver.NextSequence(ctx, f.companyID, f.journalID)
	if err != nil || second != 2 {
		t.Fatalf("second NextSequence = %d, %v", second, err)
	}
	if _, err := driver.NextSequence(ctx, f.companyID, types.NewJournalID()); err == nil {
		t.Fatal("expected sequence allocation for a missing journal to fail")
	}
}

// Cover NewDriver success (including currency seeding) and NewDriverWithOptions
// pool tuning, plus the construction failure branches that do not require a
// working database.
func TestCoverageR3NewDriverConstruction(t *testing.T) {
	ctx := context.Background()

	schemaDriver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for NewDriver success coverage: %v", err)
	}
	var schema string
	if err := schemaDriver.Pool().QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatalf("read isolated schema: %v", err)
	}
	dsn, err := r3DSNWithSearchPath(getTestPostgresConn(), schema)
	if err != nil {
		t.Fatalf("build isolated schema DSN: %v", err)
	}

	driver, err := postgres.NewDriver(ctx, dsn)
	if err != nil {
		t.Fatalf("NewDriver against isolated schema %s: %v", schema, err)
	}
	if err := driver.Ping(ctx); err != nil {
		driver.Close()
		t.Fatalf("NewDriver returned a driver that cannot ping: %v", err)
	}
	driver.Close()

	tuned, err := postgres.NewDriverWithOptions(ctx, dsn,
		postgres.WithMaxConns(2), postgres.WithMinConns(1))
	if err != nil {
		t.Fatalf("NewDriverWithOptions against isolated schema %s: %v", schema, err)
	}
	defer tuned.Close()
	config := tuned.Pool().Config()
	if config.MaxConns != 2 || config.MinConns != 1 {
		t.Fatalf("pool limits = max %d, min %d; want 2 and 1", config.MaxConns, config.MinConns)
	}

	if _, err := postgres.NewDriverWithOptions(ctx, dsn,
		postgres.WithMaxConns(1), postgres.WithMinConns(2)); err == nil {
		t.Fatal("expected invalid pool connection limits to fail")
	}
}

// A closed local port makes ParseConfig succeed but Ping fail deterministically.
func TestCoverageR3NewDriverPingFailure(t *testing.T) {
	ctx := context.Background()
	const unreachable = "postgres://osm@127.0.0.1:1/accounting_test?sslmode=disable&connect_timeout=1"
	if driver, err := postgres.NewDriver(ctx, unreachable); err == nil {
		driver.Close()
		t.Fatal("expected unreachable PostgreSQL DSN to fail")
	}
}
