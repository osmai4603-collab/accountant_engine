package postgresstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/modules/ifrs15"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/storage/postgres"
)

func TestContractStoreRequiresPool(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, ErrDatabaseRequired) {
		t.Fatalf("New(nil) error = %v", err)
	}
}

func TestStoredContractJSONRoundTripPreservesRecognitionReceipt(t *testing.T) {
	currencyAmount, err := types.NewMoneyFromString("100.00", "USD")
	if err != nil {
		t.Fatal(err)
	}
	obligation := ifrs15.PerformanceObligation{
		ID: uuid.New(), Description: "Support service", StandalonePrice: currencyAmount,
		RecognitionPattern: ifrs15.OverTime,
		StartDate:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:            time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	contract, err := ifrs15.NewContract(uuid.New(), uuid.New(), currencyAmount, []ifrs15.PerformanceObligation{obligation})
	if err != nil {
		t.Fatal(err)
	}
	eventID := uuid.New()
	contract.RecognitionEventHistory = []ifrs15.RecognitionEventRecord{{
		EventID: eventID, PayloadHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Entry: journal.JournalEntry{
			ID: types.JournalEntryID(uuid.New()), SourceModule: "ifrs15", ReferenceID: eventID.String(),
		},
	}}
	if err := contract.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeContract(data, contract.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.RecognitionEventHistory) != 1 || got.RecognitionEventHistory[0].EventID != eventID ||
		got.RecognitionEventHistory[0].Entry.ID != contract.RecognitionEventHistory[0].Entry.ID {
		t.Fatalf("recognition receipt was not retained: %+v", got.RecognitionEventHistory)
	}
	if _, err := decodeContract(data, uuid.New()); err == nil {
		t.Fatal("contract row with a mismatched ID was accepted")
	}
}

func TestPostgresContractStoreRoundTripAndSoftDelete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
	schemaName := "ifrs15_store_test_" + uuid.NewString()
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
	companyID := types.NewCompanyID()
	if err := driver.CreateCompany(ctx, masterdata.Company{
		ID: companyID, Code: "IFRS15-" + uuid.NewString()[:8], LegalName: "IFRS 15 store test",
		FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true,
	}); err != nil {
		t.Fatalf("create test company: %v", err)
	}
	store, err := New(testPool)
	if err != nil {
		t.Fatal(err)
	}
	amount, _ := types.NewMoneyFromString("100.00", "USD")
	obligation := ifrs15.PerformanceObligation{
		ID: uuid.New(), Description: "Hosted support", StandalonePrice: amount,
		RecognitionPattern: ifrs15.OverTime,
		StartDate:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:            time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	contract, err := ifrs15.NewContract(uuid.New(), uuid.UUID(companyID), amount, []ifrs15.PerformanceObligation{obligation})
	if err != nil {
		t.Fatal(err)
	}
	contract.RecognitionEventHistory = []ifrs15.RecognitionEventRecord{{
		EventID: uuid.New(), PayloadHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Entry: journal.JournalEntry{ID: types.JournalEntryID(uuid.New()), SourceModule: "ifrs15"},
	}}
	contract.RecognitionEventHistory[0].Entry.ReferenceID = contract.RecognitionEventHistory[0].EventID.String()
	if err := store.SaveContract(ctx, uuid.UUID(companyID), contract); err != nil {
		t.Fatalf("save contract: %v", err)
	}
	got, err := store.GetContract(ctx, uuid.UUID(companyID), contract.ID)
	if err != nil || len(got.RecognitionEventHistory) != 1 {
		t.Fatalf("load saved contract = %+v, err=%v", got, err)
	}
	contracts, err := store.ListContracts(ctx, uuid.UUID(companyID))
	if err != nil || len(contracts) != 1 || contracts[0].ID != contract.ID {
		t.Fatalf("list contracts = %+v, err=%v", contracts, err)
	}
	if err := store.DeleteContract(ctx, uuid.UUID(companyID), contract.ID); err != nil {
		t.Fatalf("soft delete contract: %v", err)
	}
	if _, err := store.GetContract(ctx, uuid.UUID(companyID), contract.ID); !errors.Is(err, ifrs15.ErrContractNotFound) {
		t.Fatalf("get deleted contract error = %v", err)
	}
	if err := store.SaveContract(ctx, uuid.UUID(companyID), contract); !errors.Is(err, ErrContractAlreadyDeleted) {
		t.Fatalf("replace deleted contract error = %v", err)
	}
	if _, err := store.ListContracts(ctx, uuid.UUID(companyID)); err != nil {
		t.Fatal(fmt.Errorf("list after soft delete: %w", err))
	}
}
