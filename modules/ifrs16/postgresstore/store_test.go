package postgresstore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accounting_engine/modules/ifrs16"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accounting_engine/storage/postgres"
	"github.com/shopspring/decimal"
)

func TestLeaseContractStoreRequiresPool(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, ErrDatabaseRequired) {
		t.Fatalf("New(nil) error = %v", err)
	}
}

func TestDecodeRejectsContractProjectionMismatch(t *testing.T) {
	zero, _ := types.NewMoneyFromString("0", "USD")
	payment, _ := types.NewMoneyFromString("100", "USD")
	contract, err := ifrs16.NewLeaseContract(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), decimal.RequireFromString("0.10"),
		[]ifrs16.LeasePayment{{DueDate: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Amount: payment}},
		zero, zero, zero, 1,
	)
	if err != nil {
		t.Fatal(err)
	}
	contract = contract.WithReference("lease-projection-test")
	data, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeContract(data, contract.Reference, contract.Currency, contract.CommencementDate); err != nil {
		t.Fatalf("valid lease payload: %v", err)
	}
	if _, err := decodeContract(data, contract.Reference, "EUR", contract.CommencementDate); err == nil {
		t.Fatal("currency column disagrees with JSON payload")
	}
	if _, err := decodeContract(data, contract.Reference, contract.Currency, contract.CommencementDate.AddDate(0, 0, 1)); err == nil {
		t.Fatal("commencement date column disagrees with JSON payload")
	}
}

func TestPostgresLeaseContractStoreRoundTripTenantIsolationAndSoftDelete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	databaseURL := os.Getenv("POSTGRES_URL")
	if databaseURL == "" {
		databaseURL = "postgres://osm@localhost:5432/accounting_test?sslmode=disable&host=/var/run/postgresql"
	}
	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Skipf("PostgreSQL integration is unavailable: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Skipf("PostgreSQL integration is unavailable: %v", err)
	}
	schemaName := "ifrs16_store_test_" + uuid.NewString()
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated schema: %v", err)
	}
	var testPool *pgxpool.Pool
	t.Cleanup(func() {
		if testPool != nil {
			testPool.Close()
		}
		_, _ = adminPool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		adminPool.Close()
	})
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	testPool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres.EnsureSchema(ctx, testPool); err != nil {
		t.Fatalf("apply isolated schema migrations: %v", err)
	}
	driver := postgres.NewDriverWithPool(testPool)
	companyA, companyB := types.NewCompanyID(), types.NewCompanyID()
	for i, companyID := range []types.CompanyID{companyA, companyB} {
		if err := driver.CreateCompany(ctx, masterdata.Company{
			ID: companyID, Code: "IFRS16-" + uuid.NewString()[:8], LegalName: "IFRS 16 lease store test",
			FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true,
		}); err != nil {
			t.Fatalf("create test company %d: %v", i, err)
		}
	}
	store, err := New(testPool)
	if err != nil {
		t.Fatal(err)
	}
	zero, _ := types.NewMoneyFromString("0", "USD")
	amount, _ := types.NewMoneyFromString("112", "USD")
	contract, err := ifrs16.NewLeaseContractWithInitialMeasurementEvidence(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ifrs16.LeaseInitialMeasurementEvidence{
			DiscountRate: ifrs16.LeaseDiscountRateEvidence{
				Kind: ifrs16.LeaseDiscountRateIBR, AnnualRate: decimal.RequireFromString("0.12"),
				Source: "treasury curve", Reference: "ibr-2026", SelectionRationale: "Host conclusion.",
				AssessmentDate: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
				EffectiveFrom:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			DismantlingProvision: zero, DismantlingProvisionEvidenceRef: "",
		},
		[]ifrs16.LeasePayment{{DueDate: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Amount: amount}},
		zero, zero, zero, 1,
	)
	if err != nil {
		t.Fatal(err)
	}
	contract = contract.WithReference("lease/2026/01")
	if err := store.SaveLeaseContract(ctx, uuid.UUID(companyA), contract); err != nil {
		t.Fatalf("save lease: %v", err)
	}
	got, err := store.GetLeaseContract(ctx, uuid.UUID(companyA), contract.Reference)
	if err != nil || got.DiscountRateEvidence == nil ||
		got.DiscountRateEvidence.Reference != contract.DiscountRateEvidence.Reference {
		t.Fatalf("load saved lease = %+v, err=%v", got, err)
	}
	if _, err := store.GetLeaseContract(ctx, uuid.UUID(companyB), contract.Reference); !errors.Is(err, ifrs16.ErrLeaseContractNotFound) {
		t.Fatalf("cross-tenant lease lookup error = %v", err)
	}
	leases, err := store.ListLeaseContracts(ctx, uuid.UUID(companyA))
	if err != nil || len(leases) != 1 || leases[0].Reference != contract.Reference {
		t.Fatalf("list leases = %+v, err=%v", leases, err)
	}
	if err := store.DeleteLeaseContract(ctx, uuid.UUID(companyA), contract.Reference); err != nil {
		t.Fatalf("soft delete lease: %v", err)
	}
	if _, err := store.GetLeaseContract(ctx, uuid.UUID(companyA), contract.Reference); !errors.Is(err, ifrs16.ErrLeaseContractNotFound) {
		t.Fatalf("get deleted lease error = %v", err)
	}
	if err := store.SaveLeaseContract(ctx, uuid.UUID(companyA), contract); !errors.Is(err, ifrs16.ErrLeaseContractAlreadyDeleted) {
		t.Fatalf("replace deleted lease error = %v", err)
	}
	if leases, err := store.ListLeaseContracts(ctx, uuid.UUID(companyA)); err != nil || len(leases) != 0 {
		t.Fatalf("list after delete = %+v, err=%v", leases, err)
	}
}
