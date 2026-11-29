package externalconsumer_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/sdk"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accounting_engine/storage/postgres"
	"github.com/shopspring/decimal"
)

const defaultExternalAdminDSN = "postgres://osm@localhost:5432/postgres?sslmode=disable&host=/var/run/postgresql"

// adminDSNForExternalHost returns the connection used only to create and drop
// the disposable database. POSTGRES_URL is honoured when supplied by CI so the
// test runs against the same server as the rest of the suite.
func adminDSNForExternalHost() string {
	if dsn := os.Getenv("EXTERNAL_POSTGRES_ADMIN_URL"); dsn != "" {
		return dsn
	}
	if dsn := os.Getenv("POSTGRES_URL"); dsn != "" {
		return dsn
	}
	return defaultExternalAdminDSN
}

func TestExternalPostgresHostJourney(t *testing.T) {
	ctx := context.Background()
	adminDSN := adminDSNForExternalHost()
	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Skipf("postgres host journey skipped (no usable admin connection): %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Skipf("postgres host journey skipped (admin ping failed): %v", err)
	}

	dbName := fmt.Sprintf("accountant_ext_%d_%s", time.Now().UnixNano(), strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	quotedDB := pgx.Identifier{dbName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+quotedDB); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated external-consumer database %s: %v", dbName, err)
	}
	t.Cleanup(func() {
		// Registered before adapter cleanup: Go runs cleanups in reverse order,
		// so every application connection is closed before DROP DATABASE.
		dropCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := adminPool.Exec(dropCtx, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); err != nil {
			t.Errorf("drop isolated external-consumer database %s: %v", dbName, err)
		}
		adminPool.Close()
	})

	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("parse admin DSN: %v", err)
	}
	u.Path = "/" + dbName
	appDSN := u.String()

	adapter, err := postgres.New(ctx, appDSN)
	if err != nil {
		t.Fatalf("connect public PostgreSQL adapter to isolated database: %v", err)
	}
	t.Cleanup(func() { adapter.Close() })

	caps := adapter.Capabilities()
	if caps.AdapterName != "postgres" || !caps.GuaranteesDurability || caps.ContractVersion == "" {
		t.Fatalf("unexpected public adapter capabilities: %+v", caps)
	}
	t.Logf("external host adapter=%s version=%s contract=%s durability=%t isolation=schema/database %s",
		caps.AdapterName, caps.AdapterVersion, caps.ContractVersion, caps.GuaranteesDurability, dbName)

	f, err := provisionExternalPostgresFixture(ctx, adapter.MasterDataStore())
	if err != nil {
		t.Fatal(err)
	}
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(adapter.Ports())).Build(ctx)
	if err != nil {
		t.Fatalf("build engine over public PostgreSQL ports: %v", err)
	}
	defer func() { _ = engine.Close() }()

	entry, err := externalPostgresEntry(f)
	if err != nil {
		t.Fatal(err)
	}
	appSvc, err := sdk.NewApplicationService(adapter.Ports())
	if err != nil {
		t.Fatalf("build public application service: %v", err)
	}
	appCtx := application.Context{
		Principal:     application.Principal{ActorID: "external-pg-host", CompanyIDs: []types.CompanyID{f.companyID}},
		CorrelationID: "external-pg-host-correlation",
		SourceSystem:  "external-consumer-postgres-host",
	}
	createDraft := func(description string) (types.JournalEntryID, error) {
		draft, err := appSvc.CreateDraft(ctx, application.CreateDraftCommand{
			Context: appCtx, CompanyID: f.companyID, JournalID: f.journalID,
			FiscalPeriodID: f.periodID, EffectiveDate: f.periodStart, PostingDate: f.periodStart,
			Description: description, SourceModule: "external-consumer-postgres-host",
			TransactionCurrency: "USD", ExchangeRate: "1",
			Classification: journal.EntryClassRegular, Lines: entry.Lines,
		})
		if err != nil {
			return types.JournalEntryID{}, err
		}
		return draft.Entry.ID, nil
	}
	postCtx := appCtx
	postCtx.IdempotencyKey = "external-pg-host-post-1"
	draftID, err := createDraft("External PostgreSQL host sale")
	if err != nil {
		t.Fatalf("create draft through public API: %v", err)
	}
	first, err := appSvc.Post(ctx, application.PostEntryCommand{Context: postCtx, CompanyID: f.companyID, EntryID: draftID})
	if err != nil {
		t.Fatalf("post through public API on PostgreSQL host: %v", err)
	}
	posted := first.Entry
	if posted.Status != journal.EntryPosted || len(posted.Lines) != 2 {
		t.Fatalf("unexpected posted entry: status=%q lines=%d", posted.Status, len(posted.Lines))
	}

	// Retry contract: the same draft and public idempotency key replay the stored result.
	replay, err := appSvc.Post(ctx, application.PostEntryCommand{Context: postCtx, CompanyID: f.companyID, EntryID: draftID})
	if err != nil {
		t.Fatalf("retry identical public request: %v", err)
	}
	if !replay.IdempotentReplay || replay.Entry.ID != posted.ID {
		t.Fatalf("retry did not replay committed entry: replay=%+v", replay)
	}

	// A different payload under the same key fails with a stable public error kind.
	changedDraftID, err := createDraft("different payload under same key")
	if err != nil {
		t.Fatalf("create changed draft: %v", err)
	}
	_, conflictErr := appSvc.Post(ctx, application.PostEntryCommand{Context: postCtx, CompanyID: f.companyID, EntryID: changedDraftID})
	if conflictErr == nil {
		t.Fatal("same idempotency key with a different payload was accepted")
	}
	kind := "unclassified"
	for name, sentinel := range map[string]error{
		"ErrConflict":              application.ErrConflict,
		"ErrDuplicateRequest":      application.ErrDuplicateRequest,
		"ErrValidation":            application.ErrValidation,
		"ErrDependencyUnavailable": application.ErrDependencyUnavailable,
	} {
		if errors.Is(conflictErr, sentinel) {
			kind = name
			break
		}
	}
	if kind != "ErrConflict" {
		t.Fatalf("retry conflict taxonomy = %s (%v), want ErrConflict", kind, conflictErr)
	}
	t.Logf("retry conflict taxonomy=%s message=%q", kind, conflictErr.Error())
	if _, err := engine.Ledger().GetEntry(ctx, f.companyID, posted.ID); err != nil {
		t.Fatalf("read entry after rejected conflicting retry: %v", err)
	}

	// Reversal uses a distinct public idempotency key and an explicit period date.
	reverseCtx := application.WithRequestMetadata(ctx, application.RequestMetadata{
		CorrelationID:  "external-pg-host-reverse-correlation",
		IdempotencyKey: "external-pg-host-reverse-1",
		SourceSystem:   "external-consumer-postgres-host",
	})
	reversed, err := appSvc.Reverse(reverseCtx, application.ReverseEntryCommand{
		Context: application.Context{
			Principal:     application.Principal{ActorID: "external-pg-host", CompanyIDs: []types.CompanyID{f.companyID}},
			CorrelationID: "external-pg-host-reverse-correlation",
		},
		CompanyID:      f.companyID,
		EntryID:        posted.ID,
		Reason:         "external host reversal",
		EffectiveDate:  f.periodStart,
		PostingDate:    f.periodStart,
		IdempotencyKey: "external-pg-host-reverse-1",
	})
	if err != nil {
		t.Fatalf("reverse through public API on PostgreSQL host: %v", err)
	}
	if reversed.Entry.ReversalOfID == nil || *reversed.Entry.ReversalOfID != posted.ID {
		t.Fatalf("reversal linkage missing: %+v", reversed.Entry)
	}
	original, err := engine.Ledger().GetEntry(ctx, f.companyID, posted.ID)
	if err != nil {
		t.Fatalf("read original after reversal: %v", err)
	}
	if original.Status != journal.EntryReversed || original.ReversedByID == nil || *original.ReversedByID != reversed.Entry.ID {
		t.Fatalf("original was not atomically reversed: status=%q reversedBy=%v", original.Status, original.ReversedByID)
	}
	balance, err := adapter.Ports().Balance.GetAccountBalance(ctx, f.companyID, f.cashID, f.periodStart, "USD")
	if err != nil {
		t.Fatalf("read cash balance after reversal: %v", err)
	}
	if !balance.IsZero() {
		t.Fatalf("cash balance after reversal = %s, want 0", balance.String())
	}
	t.Logf("postgres host journey: post=%s reverse=%s balanceAfterReverse=%s", posted.ID, reversed.Entry.ID, balance.String())
}

type externalPostgresFixture struct {
	companyID   types.CompanyID
	journalID   types.JournalID
	cashID      types.AccountID
	revenueID   types.AccountID
	periodID    types.FiscalPeriodID
	periodStart time.Time
}

func provisionExternalPostgresFixture(ctx context.Context, md masterdata.Store) (externalPostgresFixture, error) {
	var f externalPostgresFixture
	f.companyID = types.NewCompanyID()
	if err := md.CreateCompany(ctx, masterdata.Company{
		ID: f.companyID, Code: "EXT-PG-HOST", LegalName: "External PostgreSQL Host Corp",
		FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true,
	}); err != nil {
		return f, fmt.Errorf("create company: %w", err)
	}
	f.journalID = masterdata.NewJournalID()
	if err := md.CreateJournal(ctx, masterdata.Journal{
		ID: f.journalID, CompanyID: f.companyID, Code: "GENERAL", Name: "External host journal",
	}); err != nil {
		return f, fmt.Errorf("create journal: %w", err)
	}
	f.cashID = types.NewAccountID()
	f.revenueID = types.NewAccountID()
	for _, acc := range []masterdata.Account{
		{ID: f.cashID, CompanyID: f.companyID, Code: "1000", Name: "Cash", Type: masterdata.AccountTypeAsset, NormalBalance: masterdata.NormalBalanceDebit, Currency: "USD", IsActive: true},
		{ID: f.revenueID, CompanyID: f.companyID, Code: "4000", Name: "Revenue", Type: masterdata.AccountTypeIncome, NormalBalance: masterdata.NormalBalanceCredit, Currency: "USD", IsActive: true},
	} {
		if err := md.CreateAccount(ctx, acc); err != nil {
			return f, fmt.Errorf("create account %s: %w", acc.Code, err)
		}
	}

	yearID := types.NewFiscalYearID()
	f.periodStart = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := md.CreateFiscalYear(ctx, masterdata.FiscalYear{
		ID: yearID, CompanyID: f.companyID, Name: "FY2026-EXT-PG",
		StartDate: f.periodStart, EndDate: time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC),
		State: masterdata.FiscalYearOpen,
	}); err != nil {
		return f, fmt.Errorf("create fiscal year: %w", err)
	}
	f.periodID = types.NewFiscalPeriodID()
	if err := md.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{
		ID: f.periodID, CompanyID: f.companyID, FiscalYearID: yearID,
		Number: 1, Name: "January 2026", StartDate: f.periodStart,
		EndDate: time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC),
		State:   masterdata.PeriodOpen, Type: masterdata.FiscalPeriodTypeNormal,
	}); err != nil {
		return f, fmt.Errorf("create fiscal period: %w", err)
	}
	return f, nil
}

func externalPostgresEntry(f externalPostgresFixture) (journal.JournalEntry, error) {
	amount, err := types.NewMoneyFromString("125.00", "USD")
	if err != nil {
		return journal.JournalEntry{}, fmt.Errorf("create amount: %w", err)
	}
	zero, err := types.NewMoneyFromString("0", "USD")
	if err != nil {
		return journal.JournalEntry{}, fmt.Errorf("create zero amount: %w", err)
	}
	return journal.JournalEntry{
		ID: types.NewJournalEntryID(), CompanyID: f.companyID, JournalID: f.journalID,
		FiscalPeriodID: f.periodID, Status: journal.EntryDraft, Classification: journal.EntryClassRegular,
		EffectiveDate: f.periodStart, PostingDate: f.periodStart, Description: "External PostgreSQL host sale",
		SourceModule: "external-consumer-postgres-host", TransactionCurrency: "USD",
		ExchangeRate: decimal.NewFromInt(1), CreatedBy: "external-consumer-postgres-host",
		Lines: []journal.EntryLine{
			{ID: types.NewJournalEntryLineID(), AccountID: f.cashID, TransactionAmount: amount, TransactionCurrency: "USD", ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: amount, FunctionalCredit: zero},
			{ID: types.NewJournalEntryLineID(), AccountID: f.revenueID, TransactionAmount: amount, TransactionCurrency: "USD", ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: zero, FunctionalCredit: amount},
		},
	}, nil
}
