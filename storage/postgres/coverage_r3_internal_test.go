package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func r3SeedTestDSN() string {
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		dsn = "postgres://osm@localhost:5432/accounting_test?sslmode=disable&host=/var/run/postgresql"
	}
	return dsn
}

// Force seedCurrencyRegistry down its Exec error branch by pointing a pool at
// a schema that intentionally has no currencies table. NewDriver's success
// path covers the complementary INSERT and results.Close return.
func TestCoverageR3SeedCurrencyRegistryFailure(t *testing.T) {
	ctx := context.Background()
	dsn := r3SeedTestDSN()

	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("PostgreSQL not available for seedCurrencyRegistry failure coverage: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Skipf("PostgreSQL not available for seedCurrencyRegistry failure coverage: %v", err)
	}

	schemaName := "r3_seed_missing_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		adminPool.Close()
		t.Fatalf("create seed failure schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adminPool.Exec(context.WithoutCancel(ctx), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop seed failure schema: %v", err)
		}
		adminPool.Close()
	})

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create seed failure pool: %v", err)
	}
	defer pool.Close()

	if err := seedCurrencyRegistry(ctx, pool); err == nil {
		t.Fatal("expected seedCurrencyRegistry to fail without a currencies table")
	}
}
