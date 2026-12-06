package contract_parity

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

// StorageAdapterHarness wraps an adapter under test, exposing its storage.Ports,
// MasterData store, and declared Capabilities.
type StorageAdapterHarness struct {
	Name           string
	Ports          storage.Ports
	MasterData     publicmasterdata.Store
	Capabilities   storage.AdapterCapabilities
	PostgresPool   *pgxpool.Pool // available only to PostgreSQL failure-injection tests
	OpenLineExists func(context.Context, types.CompanyID, uuid.UUID) (bool, error)
	Cleanup        func()

	// SemanticDifferences records intentional, documented behavioral
	// differences observed by a scenario. It is empty when a scenario observed
	// none; the reporter never invents a value on behalf of a test.
	SemanticDifferences []string
}

// DeclareSemanticDifference records an intentional adapter difference for the
// running scenario. Tests must call it explicitly when they accept a
// difference; absence of a call means no difference was observed.
func (h *StorageAdapterHarness) DeclareSemanticDifference(description string) {
	if h == nil || strings.TrimSpace(description) == "" {
		return
	}
	h.SemanticDifferences = append(h.SemanticDifferences, description)
}

// NewMemoryStorageHarness provisions and wires an in-memory adapter for testing.
func NewMemoryStorageHarness(t *testing.T, f UnifiedFixture) *StorageAdapterHarness {
	t.Helper()
	ctx := context.Background()

	drv := memory.New()
	mdStore := drv.MasterDataStore()
	if err := ProvisionFixture(ctx, mdStore, f); err != nil {
		t.Fatalf("memory: provision fixture: %v", err)
	}

	return &StorageAdapterHarness{
		Name:         "memory",
		Ports:        drv.Ports(),
		MasterData:   mdStore,
		Capabilities: drv.Capabilities(),
		OpenLineExists: func(ctx context.Context, companyID types.CompanyID, id uuid.UUID) (bool, error) {
			_, err := drv.Driver().GetOpenLineJSON(ctx, companyID, id)
			if err != nil {
				if strings.Contains(err.Error(), "open line not found") {
					return false, nil
				}
				return false, err
			}
			return true, nil
		},
		Cleanup: func() {},
	}
}

// NewPostgresStorageHarness provisions and wires a PostgreSQL adapter in an isolated schema.
func NewPostgresStorageHarness(t *testing.T, f UnifiedFixture) *StorageAdapterHarness {
	t.Helper()
	ctx := context.Background()

	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		dsn = "postgres://osm@localhost:5432/accounting_test?sslmode=disable&host=/var/run/postgresql"
	}

	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		if os.Getenv("POSTGRES_URL") != "" {
			t.Fatalf("postgres: parse configured test database URL: %v", err)
		}
		t.Skipf("postgres: connect to test database skipped: %v", err)
		return nil
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		if os.Getenv("POSTGRES_URL") != "" {
			t.Fatalf("postgres: ping configured test database: %v", err)
		}
		t.Skipf("postgres: ping test database skipped: %v", err)
		return nil
	}

	schemaName := "parity_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		adminPool.Close()
		t.Fatalf("postgres: create isolated schema: %v", err)
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		adminPool.Close()
		t.Fatalf("postgres: parse dsn: %v", err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	config.ConnConfig.RuntimeParams["application_name"] = "acct_parity_" + strings.TrimPrefix(schemaName, "parity_")

	testPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		adminPool.Close()
		t.Fatalf("postgres: create isolated test pool: %v", err)
	}

	if err := postgres.EnsureSchema(ctx, testPool); err != nil {
		testPool.Close()
		adminPool.Close()
		t.Fatalf("postgres: initialize isolated schema: %v", err)
	}

	adapter := postgres.NewWithPool(testPool)

	mdStore := adapter.MasterDataStore()
	if err := ProvisionFixture(ctx, mdStore, f); err != nil {
		testPool.Close()
		adminPool.Close()
		t.Fatalf("postgres: provision fixture: %v", err)
	}

	return &StorageAdapterHarness{
		Name:         "postgres",
		Ports:        adapter.Ports(),
		MasterData:   mdStore,
		Capabilities: adapter.Capabilities(),
		PostgresPool: testPool,
		OpenLineExists: func(ctx context.Context, companyID types.CompanyID, id uuid.UUID) (bool, error) {
			var exists bool
			err := testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subledger_open_lines WHERE company_id=$1 AND id=$2)`, uuid.UUID(companyID), id).Scan(&exists)
			if err != nil && errors.Is(err, pgx.ErrNoRows) {
				return false, nil
			}
			return exists, err
		},
		Cleanup: func() {
			adapter.Close()
			testPool.Close()
			_, _ = adminPool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
			adminPool.Close()
		},
	}
}

// ForEachStorageAdapter runs a test body across Memory and Postgres adapters with freshly isolated state.
func ForEachStorageAdapter(t *testing.T, scenarioName string, testFn func(t *testing.T, h *StorageAdapterHarness, f UnifiedFixture)) {
	t.Helper()

	adapters := []struct {
		name string
		ctor func(t *testing.T, f UnifiedFixture) *StorageAdapterHarness
	}{
		{name: "memory", ctor: NewMemoryStorageHarness},
		{name: "postgres", ctor: NewPostgresStorageHarness},
	}

	for _, tc := range adapters {
		t.Run(tc.name+"/"+scenarioName, func(t *testing.T) {
			start := time.Now()
			var harness *StorageAdapterHarness
			defer func() {
				differences := []string(nil)
				unexpected := []string(nil)
				var semanticDifferences []string
				if harness != nil {
					semanticDifferences = append(semanticDifferences, harness.SemanticDifferences...)
					capabilities := harness.Capabilities
					if capabilities.AdapterName != "" {
						differences = []string{
							"durability=" + boolStr(capabilities.GuaranteesDurability),
							"foreign_keys=" + boolStr(capabilities.EnforcesForeignKeys),
							"serializable=" + boolStr(capabilities.SupportsSerializable),
							"savepoints=" + boolStr(capabilities.SupportsSavepoints),
						}
					}
				}
				if t.Failed() {
					unexpected = []string{"contract assertions failed; see test logs"}
				}
				GlobalReporter.Record(ScenarioResult{
					ScenarioName:          scenarioName,
					AdapterName:           tc.name,
					EngineVersion:         EngineVersion(),
					Passed:                !t.Failed() && !t.Skipped(),
					Skipped:               t.Skipped(),
					CapabilityDifferences: differences,
					SemanticDifferences:   semanticDifferences,
					UnexpectedDifferences: unexpected,
					ExecutionDuration:     time.Since(start),
				})
			}()

			fixture := NewUnifiedFixture()
			harness = tc.ctor(t, fixture)
			if harness == nil {
				return
			}
			defer harness.Cleanup()

			testFn(t, harness, fixture)
		})
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
