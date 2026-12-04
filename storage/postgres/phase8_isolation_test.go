package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	publicgovernance "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/governance"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/ledger"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
	"github.com/osmai4603-collab/accountant_engine/storage/postgres"
	"github.com/shopspring/decimal"
)

type phase8CompanyFixture struct {
	companyID  types.CompanyID
	journalID  types.JournalID
	periodID   types.FiscalPeriodID
	debitID    types.AccountID
	creditID   types.AccountID
	functional string
}

func TestMultiLedgerMigrationRollbackSafety(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("isolated PostgreSQL unavailable: %v", err)
	}
	defer driver.Close()
	f := phase8ProvisionCompany(t, ctx, driver, "MULTI-LEDGER-MIGRATION-SAFETY")
	phase8PostgresCommit(t, ctx, driver, f, "rollback-preservation-post")
	var movesBefore, linesBefore, balancesBefore, auditBefore int
	if err := driver.Pool().QueryRow(ctx, `SELECT
		(SELECT count(*) FROM account_moves WHERE company_id=$1),
		(SELECT count(*) FROM account_move_lines WHERE company_id=$1),
		(SELECT count(*) FROM account_balances WHERE company_id=$1),
		(SELECT count(*) FROM financial_audit_logs WHERE company_id=$1)`, uuid.UUID(f.companyID)).Scan(&movesBefore, &linesBefore, &balancesBefore, &auditBefore); err != nil {
		t.Fatal(err)
	}
	rollbackSteps := multiLedgerRollbackSteps(t, ctx, driver.Pool())
	if err := postgres.MigrateDown(ctx, driver.Pool(), rollbackSteps); err != nil {
		t.Fatalf("primary-only rollback should succeed: %v", err)
	}
	if err := postgres.MigrateUp(ctx, driver.Pool()); err != nil {
		t.Fatalf("migration reapply after rollback: %v", err)
	}
	var movesAfter, linesAfter, balancesAfter, auditAfter int
	if err := driver.Pool().QueryRow(ctx, `SELECT
		(SELECT count(*) FROM account_moves WHERE company_id=$1),
		(SELECT count(*) FROM account_move_lines WHERE company_id=$1),
		(SELECT count(*) FROM account_balances WHERE company_id=$1),
		(SELECT count(*) FROM financial_audit_logs WHERE company_id=$1)`, uuid.UUID(f.companyID)).Scan(&movesAfter, &linesAfter, &balancesAfter, &auditAfter); err != nil {
		t.Fatal(err)
	}
	if movesAfter != movesBefore || linesAfter != linesBefore || balancesAfter != balancesBefore || auditAfter != auditBefore {
		t.Fatalf("accounting data changed across rollback/reapply: moves %d/%d lines %d/%d balances %d/%d audit %d/%d", movesBefore, movesAfter, linesBefore, linesAfter, balancesBefore, balancesAfter, auditBefore, auditAfter)
	}

	secondaryCtx := storage.WithLedgerContext(storage.WithCompanyContext(ctx, f.companyID), "SECONDARY")
	if err := driver.WithCompanyTx(secondaryCtx, uuid.UUID(f.companyID), func(pgx.Tx) error { return nil }); err != nil {
		t.Fatalf("register secondary ledger: %v", err)
	}
	rollbackSteps = multiLedgerRollbackSteps(t, ctx, driver.Pool())
	if err := postgres.MigrateDown(ctx, driver.Pool(), rollbackSteps); err == nil {
		t.Fatal("rollback must refuse while non-primary ledger exists")
	}
	var secondaryCount int
	if err := driver.Pool().QueryRow(ctx, `SELECT count(*) FROM company_ledgers WHERE company_id=$1 AND ledger_id='SECONDARY'`, uuid.UUID(f.companyID)).Scan(&secondaryCount); err != nil {
		t.Fatal(err)
	}
	if secondaryCount != 1 {
		t.Fatalf("rollback refusal changed secondary ledger metadata: count=%d", secondaryCount)
	}
}

func multiLedgerRollbackSteps(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	const multiLedgerMigrationVersion = int64(202611290001)
	var steps int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations WHERE version >= $1`,
		multiLedgerMigrationVersion).Scan(&steps); err != nil {
		t.Fatalf("count migrations through multi-ledger version: %v", err)
	}
	if steps == 0 {
		t.Fatal("multi-ledger migration is not applied")
	}
	return steps
}

func phase8ProvisionCompany(t *testing.T, ctx context.Context, driver interface {
	CreateCompany(context.Context, masterdata.Company) error
	CreateJournal(context.Context, masterdata.Journal) error
	CreateAccount(context.Context, masterdata.Account) error
	CreateFiscalYear(context.Context, masterdata.FiscalYear) error
	CreateFiscalPeriod(context.Context, masterdata.FiscalPeriod) error
}, code string) phase8CompanyFixture {
	t.Helper()
	companyID := types.NewCompanyID()
	journalID := types.JournalID(masterdata.NewJournalID())
	yearID := types.NewFiscalYearID()
	periodID := types.NewFiscalPeriodID()
	debitID := types.NewAccountID()
	creditID := types.NewAccountID()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := driver.CreateCompany(ctx, masterdata.Company{
		ID: companyID, Code: code, LegalName: "Phase 8 " + code,
		FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true,
	}); err != nil {
		t.Fatalf("create company %s: %v", code, err)
	}
	if err := driver.CreateJournal(ctx, masterdata.Journal{
		ID: masterdata.JournalID(journalID), CompanyID: companyID, Code: "GEN", Name: "General",
	}); err != nil {
		t.Fatalf("create journal: %v", err)
	}
	if err := driver.CreateFiscalYear(ctx, masterdata.FiscalYear{
		ID: yearID, CompanyID: companyID, Name: "FY2026",
		StartDate: start, EndDate: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		State: masterdata.FiscalYearOpen,
	}); err != nil {
		t.Fatalf("create fiscal year: %v", err)
	}
	if err := driver.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{
		ID: periodID, CompanyID: companyID, FiscalYearID: yearID, Number: 1,
		Name: "January", StartDate: start, EndDate: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		State: masterdata.PeriodOpen, Type: masterdata.FiscalPeriodTypeNormal,
	}); err != nil {
		t.Fatalf("create fiscal period: %v", err)
	}
	for _, account := range []masterdata.Account{
		{ID: debitID, CompanyID: companyID, Code: "1000", Name: "Cash",
			Type: masterdata.AccountTypeAsset, NormalBalance: masterdata.NormalBalanceDebit,
			Currency: "USD", IsActive: true},
		{ID: creditID, CompanyID: companyID, Code: "4000", Name: "Revenue",
			Type: masterdata.AccountTypeIncome, NormalBalance: masterdata.NormalBalanceCredit,
			Currency: "USD", IsActive: true},
	} {
		if err := driver.CreateAccount(ctx, account); err != nil {
			t.Fatalf("create account %s: %v", account.Code, err)
		}
	}
	return phase8CompanyFixture{
		companyID: companyID, journalID: journalID, periodID: periodID,
		debitID: debitID, creditID: creditID, functional: "USD",
	}
}

func phase8PostgresCommit(t *testing.T, ctx context.Context, driver interface {
	Execute(context.Context, func(context.Context, storage.UnitOfWork) error) error
}, f phase8CompanyFixture, key string) journal.JournalEntry {
	t.Helper()
	amount, err := types.NewMoney(decimal.NewFromInt(100), f.functional)
	if err != nil {
		t.Fatalf("money: %v", err)
	}
	zero, err := types.NewMoney(decimal.Zero, f.functional)
	if err != nil {
		t.Fatalf("zero money: %v", err)
	}
	entry := journal.JournalEntry{
		ID:             types.NewJournalEntryID(),
		CompanyID:      f.companyID,
		JournalID:      f.journalID,
		FiscalPeriodID: f.periodID,
		EffectiveDate:  time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		PostingDate:    time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		Status:         journal.EntryDraft,
		Lines: []journal.EntryLine{
			{ID: types.NewJournalEntryLineID(), AccountID: f.debitID,
				TransactionAmount: amount, TransactionCurrency: f.functional, ExchangeRate: decimal.NewFromInt(1),
				FunctionalDebit: amount, FunctionalCredit: zero},
			{ID: types.NewJournalEntryLineID(), AccountID: f.creditID,
				TransactionAmount: amount, TransactionCurrency: f.functional, ExchangeRate: decimal.NewFromInt(1),
				FunctionalDebit: zero, FunctionalCredit: amount},
		},
	}
	companyCtx := storage.WithCompanyContext(ctx, f.companyID)
	if err := driver.Execute(companyCtx, func(uowCtx context.Context, uow storage.UnitOfWork) error {
		_, postErr := uow.Posting().CommitPosting(uowCtx, storage.PostingCommit{
			Entry:     entry,
			Operation: storage.OperationPost,
			ActorID:   "phase8-rls-test",
			Idempotency: &storage.PostingIdempotency{
				Key:         key,
				Scope:       "company=" + f.companyID.String() + "|operation=post|key=" + key,
				PayloadHash: "hash-" + key,
			},
		})
		return postErr
	}); err != nil {
		t.Fatalf("commit posting: %v", err)
	}
	return entry
}

// TestPhase8PostgresRLSRuntimeIsolation proves that forced row-level security
// in the PostgreSQL adapter hides another company's committed rows even when
// the SQL is written directly against the isolated schema. Domain scope checks
// remain the first line of defence; RLS is defence in depth, not a substitute.
func TestPhase8PostgresRLSRuntimeIsolation(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("isolated PostgreSQL unavailable: %v", err)
	}
	defer driver.Close()

	companyA := phase8ProvisionCompany(t, ctx, driver, "PHASE8-A")
	companyB := phase8ProvisionCompany(t, ctx, driver, "PHASE8-B")
	entryA := phase8PostgresCommit(t, ctx, driver, companyA, "rls-key-a")
	entryB := phase8PostgresCommit(t, ctx, driver, companyB, "rls-key-b")

	// Adapter scope: B cannot read A's entry identifier through its own scope.
	if _, err := driver.GetEntry(ctx, companyB.companyID, entryA.ID); err == nil {
		t.Fatal("adapter read leaked company A entry to company B scope")
	}

	// The harness user is a superuser and would bypass RLS even with FORCE
	// enabled. Query through a plain role so the runtime policy is actually
	// evaluated; domain checks in the adapter remain the primary boundary.
	role := "phase8_rls_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	roleID := pgx.Identifier{role}.Sanitize()
	if _, err := driver.Pool().Exec(ctx, "CREATE ROLE "+roleID+" NOLOGIN"); err != nil {
		t.Skipf("cannot create non-superuser role for RLS test: %v", err)
	}
	defer func() {
		cleanupCtx := context.WithoutCancel(ctx)
		if _, err := driver.Pool().Exec(cleanupCtx, "DROP OWNED BY "+roleID); err != nil {
			t.Errorf("revoke RLS test role privileges: %v", err)
		}
		if _, err := driver.Pool().Exec(cleanupCtx, "DROP ROLE IF EXISTS "+roleID); err != nil {
			t.Errorf("drop RLS test role: %v", err)
		}
	}()
	var schema string
	if err := driver.Pool().QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatalf("current schema: %v", err)
	}
	schemaID := pgx.Identifier{schema}.Sanitize()
	if _, err := driver.Pool().Exec(ctx, "GRANT USAGE ON SCHEMA "+schemaID+" TO "+roleID); err != nil {
		t.Fatalf("grant schema usage: %v", err)
	}
	if _, err := driver.Pool().Exec(ctx, "GRANT SELECT ON ALL TABLES IN SCHEMA "+schemaID+" TO "+roleID); err != nil {
		t.Fatalf("grant table select: %v", err)
	}

	countScoped := func(viewer, target types.CompanyID) int {
		t.Helper()
		tx, err := driver.Pool().Begin(ctx)
		if err != nil {
			t.Fatalf("begin raw transaction: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleID); err != nil {
			t.Fatalf("set test role: %v", err)
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.current_company_id', $1, true)", uuid.UUID(viewer).String()); err != nil {
			t.Fatalf("set company context: %v", err)
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM account_moves WHERE company_id=$1`, uuid.UUID(target)).Scan(&count); err != nil {
			t.Fatalf("count account_moves: %v", err)
		}
		return count
	}

	if got := countScoped(companyA.companyID, companyA.companyID); got != 1 {
		t.Fatalf("company A sees %d own rows, want 1", got)
	}
	if got := countScoped(companyA.companyID, companyB.companyID); got != 0 {
		t.Fatalf("company A context sees %d company B rows, want 0", got)
	}
	if got := countScoped(companyB.companyID, companyB.companyID); got != 1 {
		t.Fatalf("company B sees %d own rows, want 1", got)
	}
	if got := countScoped(companyB.companyID, companyA.companyID); got != 0 {
		t.Fatalf("company B context sees %d company A rows, want 0", got)
	}

	// Both entries exist physically; RLS, not absence, produced the zero counts.
	var physical int
	if err := driver.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM account_moves WHERE id IN ($1, $2)`,
		uuid.UUID(entryA.ID), uuid.UUID(entryB.ID)).Scan(&physical); err != nil {
		t.Fatalf("count physical rows: %v", err)
	}
	if physical != 2 {
		t.Fatalf("physical entry rows = %d, want 2", physical)
	}
}

// TestMultiLedgerPostgresIsolation verifies the approved ledger boundary over
// the PostgreSQL adapter: two books in one company can reuse an idempotency
// key while retaining independent entries and balances.
func TestMultiLedgerPostgresIsolation(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("isolated PostgreSQL unavailable: %v", err)
	}
	defer driver.Close()
	f := phase8ProvisionCompany(t, ctx, driver, "MULTI-LEDGER-POSTGRES")

	ifrsCtx := storage.WithLedgerContext(ctx, "IFRS")
	taxCtx := storage.WithLedgerContext(ctx, "STATUTORY_TAX")
	ifrs := phase8PostgresCommit(t, ifrsCtx, driver, f, "shared-ledger-key")
	tax := phase8PostgresCommit(t, taxCtx, driver, f, "shared-ledger-key")

	if _, err := driver.GetEntry(ifrsCtx, f.companyID, tax.ID); err == nil {
		t.Fatal("IFRS ledger read a statutory tax entry")
	}
	if _, err := driver.GetEntry(taxCtx, f.companyID, ifrs.ID); err == nil {
		t.Fatal("statutory tax ledger read an IFRS entry")
	}
	ifrsEntries, err := driver.ListEntriesByDateRange(ifrsCtx, f.companyID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil || len(ifrsEntries) != 1 {
		t.Fatalf("IFRS report entries=%d err=%v; want one", len(ifrsEntries), err)
	}
	taxEntries, err := driver.ListEntriesByDateRange(taxCtx, f.companyID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil || len(taxEntries) != 1 {
		t.Fatalf("tax report entries=%d err=%v; want one", len(taxEntries), err)
	}
	for _, mapping := range []publicevents.AccountMapping{
		{CompanyID: uuid.UUID(f.companyID), EventType: "sale", LedgerID: "IFRS", DebitAccountCode: "1000", CreditAccountCode: "4000"},
		{CompanyID: uuid.UUID(f.companyID), EventType: "sale", LedgerID: "STATUTORY_TAX", DebitAccountCode: "2000", CreditAccountCode: "4000"},
	} {
		mappingCtx := ifrsCtx
		if mapping.LedgerID == "STATUTORY_TAX" {
			mappingCtx = taxCtx
		}
		if err := driver.SavePublicEventAccountMapping(mappingCtx, mapping); err != nil {
			t.Fatalf("save %s event mapping: %v", mapping.LedgerID, err)
		}
	}
	if _, err := driver.Pool().Exec(ctx, `CREATE FUNCTION reject_mapping_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.action='event.mapping_saved' AND NEW.entity_id='rollback' THEN RAISE EXCEPTION 'injected mapping audit failure'; END IF; RETURN NEW; END $$`); err != nil {
		t.Fatalf("create mapping audit fault trigger function: %v", err)
	}
	if _, err := driver.Pool().Exec(ctx, `CREATE TRIGGER reject_mapping_audit BEFORE INSERT ON financial_audit_logs FOR EACH ROW EXECUTE FUNCTION reject_mapping_audit()`); err != nil {
		t.Fatalf("create mapping audit fault trigger: %v", err)
	}
	failedMapping := publicevents.AccountMapping{CompanyID: uuid.UUID(f.companyID), EventType: "rollback", LedgerID: "IFRS", DebitAccountCode: "1000", CreditAccountCode: "4000"}
	if err := driver.SavePublicEventAccountMapping(ifrsCtx, failedMapping); err == nil {
		t.Fatal("expected event mapping save to fail when its audit insert fails")
	}
	if _, err := driver.Pool().Exec(ctx, `DROP TRIGGER reject_mapping_audit ON financial_audit_logs; DROP FUNCTION reject_mapping_audit()`); err != nil {
		t.Fatalf("drop mapping audit fault trigger: %v", err)
	}
	var failedMappingRows, failedAuditRows int
	if err := driver.Pool().QueryRow(ctx, `SELECT count(*) FROM public_event_account_mappings WHERE company_id=$1 AND event_type='rollback' AND ledger_id='IFRS'`, uuid.UUID(f.companyID)).Scan(&failedMappingRows); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pool().QueryRow(ctx, `SELECT count(*) FROM financial_audit_logs WHERE company_id=$1 AND ledger_id='IFRS' AND entity_type='event_mapping' AND entity_id='rollback'`, uuid.UUID(f.companyID)).Scan(&failedAuditRows); err != nil {
		t.Fatal(err)
	}
	if failedMappingRows != 0 || failedAuditRows != 0 {
		t.Fatalf("failed mapping save leaked mapping=%d audit=%d rows", failedMappingRows, failedAuditRows)
	}
	if _, found, err := driver.GetPublicEventAccountMapping(ifrsCtx, uuid.UUID(f.companyID), "sale", "STATUTORY_TAX"); err != nil || found {
		t.Fatalf("IFRS context read another ledger's event mapping: found=%v err=%v", found, err)
	}
	verifyLedgerRLS(t, driver, f.companyID, "IFRS", 1)
	foreignReversal := p2PostgresEntry(f, types.NewJournalEntryID(), 0)
	if _, err := driver.CommitPosting(taxCtx, storage.PostingCommit{
		Entry: foreignReversal, Operation: storage.OperationReverse, OriginalEntryID: &ifrs.ID,
	}); err == nil {
		t.Fatal("expected PostgreSQL to reject cross-ledger reversal")
	}
	ifrsBalance, err := driver.GetAccountBalance(ifrsCtx, f.companyID, f.debitID, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "USD")
	if err != nil || !ifrsBalance.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("IFRS balance = %s, %v; want 100", ifrsBalance, err)
	}
	taxBalance, err := driver.GetAccountBalance(taxCtx, f.companyID, f.debitID, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "USD")
	if err != nil || !taxBalance.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("statutory tax balance = %s, %v; want 100", taxBalance, err)
	}
	storedIFRS, err := driver.GetEntry(ifrsCtx, f.companyID, ifrs.ID)
	if err != nil {
		t.Fatal(err)
	}
	reversal := storedIFRS
	reversal.ID = types.NewJournalEntryID()
	reversal.Status = journal.EntryDraft
	reversal.SequenceNumber = 0
	reversal.ReversedByID = nil
	reversal.ReversalOfID = nil
	reversal.Lines = append([]journal.EntryLine(nil), storedIFRS.Lines...)
	zeroUSD, _ := types.NewMoneyFromString("0", "USD")
	for i := range reversal.Lines {
		line := &reversal.Lines[i]
		line.ID = types.NewJournalEntryLineID()
		line.FunctionalDebit, line.FunctionalCredit = line.FunctionalCredit, line.FunctionalDebit
		if line.FunctionalDebit.Amount().IsZero() {
			line.FunctionalDebit = zeroUSD
		}
		if line.FunctionalCredit.Amount().IsZero() {
			line.FunctionalCredit = zeroUSD
		}
	}
	if _, err := driver.CommitPosting(ifrsCtx, storage.PostingCommit{
		Entry: reversal, Operation: storage.OperationReverse, OriginalEntryID: &storedIFRS.ID,
	}); err != nil {
		t.Fatalf("post IFRS reversal: %v", err)
	}
	ifrsBalance, err = driver.GetAccountBalance(ifrsCtx, f.companyID, f.debitID, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "USD")
	if err != nil || !ifrsBalance.IsZero() {
		t.Fatalf("IFRS balance after reversal = %s, %v; want zero", ifrsBalance, err)
	}
	taxBalance, err = driver.GetAccountBalance(taxCtx, f.companyID, f.debitID, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "USD")
	if err != nil || !taxBalance.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("tax balance contaminated by IFRS reversal = %s, %v; want 100", taxBalance, err)
	}
	ifrsEntries, err = driver.ListEntriesByDateRange(ifrsCtx, f.companyID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil || len(ifrsEntries) != 2 {
		t.Fatalf("IFRS report after reversal entries=%d err=%v; want original and reversal", len(ifrsEntries), err)
	}
	ifrsTxBalances, err := driver.GetTransactionBalances(ifrsCtx, ledger.ForeignCurrencyBalanceFilter{CompanyID: f.companyID, TransactionCurrency: "USD"})
	if err != nil || len(ifrsTxBalances) == 0 || !ifrsTxBalances[0].FunctionalNet.Amount().IsZero() {
		t.Fatalf("IFRS transaction balance report=%+v err=%v; want zero net", ifrsTxBalances, err)
	}

	failedCtx := storage.WithLedgerContext(storage.WithCompanyContext(ctx, f.companyID), "FAILED")
	injected := errors.New("ledger-scoped injected failure")
	failedCtx = storage.WithFaultInjector(failedCtx, func(point storage.FaultPoint) error {
		if point == storage.FaultBeforeCommit {
			return injected
		}
		return nil
	})
	failedEntry := p2PostgresEntry(f, types.NewJournalEntryID(), 0)
	if _, err := driver.CommitPosting(failedCtx, storage.PostingCommit{Entry: failedEntry, Operation: storage.OperationPost}); !errors.Is(err, injected) {
		t.Fatalf("faulted ledger post = %v, want injected error", err)
	}
	if _, err := driver.GetEntry(failedCtx, f.companyID, failedEntry.ID); err == nil {
		t.Fatal("faulted post left an entry in the failed ledger")
	}
	var failedLedgerRows int
	if err := driver.Pool().QueryRow(ctx, `SELECT count(*) FROM company_ledgers WHERE company_id=$1 AND ledger_id='FAILED'`, uuid.UUID(f.companyID)).Scan(&failedLedgerRows); err != nil {
		t.Fatal(err)
	}
	if failedLedgerRows != 0 {
		t.Fatalf("failed posting leaked ledger registry/audit metadata: count=%d", failedLedgerRows)
	}

	ifrsSnapshot, err := driver.GetAuditVerificationSnapshot(ifrsCtx, f.companyID)
	if err != nil || len(ifrsSnapshot.Logs) < 2 || ifrsSnapshot.Logs[0].Action != "ledger.created" || !hasAuditAction(ifrsSnapshot.Logs, "event.mapping_saved") {
		t.Fatalf("IFRS audit snapshot logs=%d err=%v", len(ifrsSnapshot.Logs), err)
	}
	taxSnapshot, err := driver.GetAuditVerificationSnapshot(taxCtx, f.companyID)
	if err != nil || len(taxSnapshot.Logs) < 2 || taxSnapshot.Logs[0].Action != "ledger.created" || !hasAuditAction(taxSnapshot.Logs, "event.mapping_saved") {
		t.Fatalf("tax audit snapshot logs=%d err=%v", len(taxSnapshot.Logs), err)
	}
	for ledgerID, want := range map[string]int64{"IFRS": 0, "STATUTORY_TAX": 10000} {
		var balance int64
		if err := driver.Pool().QueryRow(ctx, `SELECT COALESCE(SUM((period_debit-period_credit)*100),0)::bigint FROM account_balances WHERE company_id=$1 AND ledger_id=$2 AND account_id=$3`, uuid.UUID(f.companyID), ledgerID, uuid.UUID(f.debitID)).Scan(&balance); err != nil {
			t.Fatal(err)
		}
		if balance != want {
			t.Fatalf("materialized %s account balance minor units=%d want=%d", ledgerID, balance, want)
		}
	}
}

func hasAuditAction(logs []publicgovernance.AuditLog, action string) bool {
	for _, log := range logs {
		if log.Action == action {
			return true
		}
	}
	return false
}

func verifyLedgerRLS(t *testing.T, driver interface{ Pool() *pgxpool.Pool }, companyID types.CompanyID, ledgerID string, want int) {
	t.Helper()
	ctx := context.Background()
	role := "multiledger_rls_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	roleID := pgx.Identifier{role}.Sanitize()
	if _, err := driver.Pool().Exec(ctx, "CREATE ROLE "+roleID+" NOLOGIN"); err != nil {
		t.Fatalf("create RLS role: %v", err)
	}
	defer func() { _, _ = driver.Pool().Exec(context.Background(), "DROP ROLE IF EXISTS "+roleID) }()
	var schema string
	if err := driver.Pool().QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	schemaID := pgx.Identifier{schema}.Sanitize()
	if _, err := driver.Pool().Exec(ctx, "GRANT USAGE ON SCHEMA "+schemaID+" TO "+roleID); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Pool().Exec(ctx, "GRANT SELECT ON account_moves, account_move_lines, account_balances, company_ledgers, public_event_account_mappings TO "+roleID); err != nil {
		t.Fatal(err)
	}
	tx, err := driver.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.current_company_id',$1,true), set_config('app.current_ledger_id',$2,true)", uuid.UUID(companyID).String(), ledgerID); err != nil {
		t.Fatal(err)
	}
	var own, other int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_moves WHERE company_id=$1`, uuid.UUID(companyID)).Scan(&own); err != nil {
		t.Fatal(err)
	}
	otherLedger := "STATUTORY_TAX"
	if ledgerID == otherLedger {
		otherLedger = "IFRS"
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_moves WHERE company_id=$1 AND ledger_id=$2`, uuid.UUID(companyID), otherLedger).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if own != want || other != 0 {
		t.Fatalf("RLS company=%s ledger=%s sees own=%d other=%d, want own=%d other=0", companyID, ledgerID, own, other, want)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public_event_account_mappings WHERE company_id=$1`, uuid.UUID(companyID)).Scan(&own); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public_event_account_mappings WHERE company_id=$1 AND ledger_id=$2`, uuid.UUID(companyID), otherLedger).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if own != 1 || other != 0 {
		t.Fatalf("event mapping RLS company=%s ledger=%s sees own=%d other=%d, want own=1 other=0", companyID, ledgerID, own, other)
	}
}
