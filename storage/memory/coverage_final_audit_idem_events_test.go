package memory

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	publicgovernance "github.com/osmai4603-collab/accounting_engine/pkg/api/v1/governance"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	publicevents "github.com/osmai4603-collab/accounting_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/storage"
)

func TestCoverageFinalAuditErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if err := ro.AppendAudit(ctx, storage.AuditRecord{CompanyID: f.companyID}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only AppendAudit = %v", err)
	}
	if _, err := ro.AppendAuditLogAtomic(ctx, publicgovernance.AuditLog{CompanyID: f.companyID}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only AppendAuditLogAtomic = %v", err)
	}
	if _, err := ro.appendAuditLogAtomicLocked(publicgovernance.AuditLog{CompanyID: f.companyID}, storage.DefaultLedgerID); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only appendAuditLogAtomicLocked = %v", err)
	}
	if err := ro.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 1, Version: 1, LogHash: strings.Repeat("a", 64),
	}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only SetExternalAuditCheckpoint = %v", err)
	}

	if last, err := d.GetLastAuditLogForCompany(ctx, f.companyID); err != nil || last != nil {
		t.Fatalf("GetLastAuditLogForCompany without logs = %+v, %v", last, err)
	}
	if err := d.IterateAuditLogs(ctx, f.companyID, nil); !errors.Is(err, publicgovernance.ErrInvalidAuditSnapshot) {
		t.Fatalf("IterateAuditLogs nil fn = %v", err)
	}

	if _, err := d.AppendAuditLogAtomic(ctx, publicgovernance.AuditLog{
		CompanyID: f.companyID, Action: "POST",
		Timestamp: time.Date(2026, 1, 1, 12, 0, 0, 0, time.FixedZone("offset", 3600)),
		Payload:   []byte(`{"a":1}`),
	}); err != nil {
		t.Fatalf("AppendAuditLogAtomic: %v", err)
	}
	last, err := d.GetLastAuditLogForCompany(ctx, f.companyID)
	if err != nil || last == nil || last.Timestamp.Location() != time.UTC {
		t.Fatalf("GetLastAuditLogForCompany = %+v, %v", last, err)
	}
	wantErr := errors.New("cf iterator error")
	if err := d.IterateAuditLogs(ctx, f.companyID, func(publicgovernance.AuditLog) error { return wantErr }); !errors.Is(err, wantErr) {
		t.Fatalf("IterateAuditLogs callback error = %v", err)
	}

	validHash := strings.Repeat("a", 64)
	if err := d.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 1, Version: 1, LogHash: "not-a-hash",
	}); !errors.Is(err, publicgovernance.ErrInvalidAuditCheckpoint) {
		t.Fatalf("invalid checkpoint hash = %v", err)
	}
	if err := d.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 5, Version: 2, LogHash: validHash,
	}); err != nil {
		t.Fatalf("SetExternalAuditCheckpoint: %v", err)
	}
	if err := d.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 6, Version: 2, LogHash: validHash,
	}); !errors.Is(err, publicgovernance.ErrInvalidAuditCheckpoint) {
		t.Fatalf("stale checkpoint version = %v", err)
	}
	if err := d.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 4, Version: 3, LogHash: validHash,
	}); !errors.Is(err, publicgovernance.ErrInvalidAuditCheckpoint) {
		t.Fatalf("stale checkpoint sequence = %v", err)
	}
	if err := d.SetExternalAuditCheckpoint(ctx, f.companyID, publicgovernance.AuditCheckpoint{
		CompanyID: f.companyID, SequenceNumber: 6, Version: 3, LogHash: validHash,
	}); err != nil {
		t.Fatalf("newer checkpoint: %v", err)
	}
}

func TestCoverageFinalIdempotencyErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if _, _, err := ro.Claim(ctx, storage.IdempotencyRecord{CompanyID: f.companyID, Key: "ro"}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only Claim = %v", err)
	}
	if err := ro.Complete(ctx, f.companyID, "ro", "h", types.NewJournalEntryID(), nil); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only Complete = %v", err)
	}
	if err := ro.Fail(ctx, f.companyID, "ro", "h", "failed"); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only Fail = %v", err)
	}

	rec := storage.IdempotencyRecord{CompanyID: f.companyID, Key: "cf-idem", Operation: "post", PayloadHash: "h1"}
	if _, claimed, err := d.Claim(ctx, rec); err != nil || !claimed {
		t.Fatalf("Claim = %v, %v", claimed, err)
	}
	if _, _, err := d.Claim(ctx, storage.IdempotencyRecord{
		CompanyID: f.companyID, Key: "cf-idem", Operation: "post", PayloadHash: "h2",
	}); !errors.Is(err, storage.ErrIdempotencyPayloadConflict) {
		t.Fatalf("Claim payload conflict = %v", err)
	}
	// Empty hashes are treated as compatible by the memory adapter.
	if _, claimed, err := d.Claim(ctx, storage.IdempotencyRecord{CompanyID: f.companyID, Key: "cf-empty-hash"}); err != nil || !claimed {
		t.Fatalf("Claim empty hash = %v, %v", claimed, err)
	}
	if _, _, err := d.Claim(ctx, storage.IdempotencyRecord{CompanyID: f.companyID, Key: "cf-empty-hash", PayloadHash: "h2"}); err != nil {
		t.Fatalf("Claim against empty-hash record: %v", err)
	}

	if err := d.Complete(ctx, f.companyID, "cf-unknown", "h", types.NewJournalEntryID(), nil); err == nil {
		t.Fatal("Complete on unknown key should fail")
	}
	if err := d.Fail(ctx, f.companyID, "cf-unknown", "h", "failed"); err == nil {
		t.Fatal("Fail on unknown key should fail")
	}

	ledgerCtx := storage.WithLedgerContext(ctx, "CF-IDEM")
	scoped := storage.IdempotencyRecord{CompanyID: f.companyID, Key: "cf-ledger", PayloadHash: "h"}
	if _, claimed, err := d.Claim(ledgerCtx, scoped); err != nil || !claimed {
		t.Fatalf("Claim in custom ledger = %v, %v", claimed, err)
	}
	if _, found, err := d.Lookup(ledgerCtx, f.companyID, "cf-ledger"); err != nil || !found {
		t.Fatalf("Lookup in custom ledger = %v, %v", found, err)
	}
	if _, found, err := d.Lookup(ctx, f.companyID, "cf-ledger"); err != nil || found {
		t.Fatalf("Lookup in default ledger = %v, %v", found, err)
	}
}

func TestCoverageFinalPublicEventErrorBranches(t *testing.T) {
	f := cfSeed(t)
	d, ctx := f.driver, f.ctx
	companyUUID := uuid.UUID(f.companyID)

	ro := p2MemoryDriver(t)
	ro.readOnly = true
	if _, _, err := ro.ClaimPublicEventIngestion(ctx, publicevents.Ingestion{
		CompanyID: companyUUID, SourceSystem: "src", IdempotencyKey: "ro", EventType: "E",
	}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only ClaimPublicEventIngestion = %v", err)
	}
	if err := ro.CompletePublicEventIngestionForSource(ctx, companyUUID, "src", "ro", "h", journalEntryForEvents(f.accountID)); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only CompletePublicEventIngestionForSource = %v", err)
	}
	if err := ro.FailPublicEventIngestionForSource(ctx, companyUUID, "src", "ro", publicevents.FailureClassTransient, "why"); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only FailPublicEventIngestionForSource = %v", err)
	}
	if err := ro.SavePublicEventAccountMapping(ctx, publicevents.AccountMapping{
		CompanyID: companyUUID, EventType: "E", LedgerID: "L",
	}); !errors.Is(err, ErrReadOnlyTransaction) {
		t.Fatalf("read-only SavePublicEventAccountMapping = %v", err)
	}

	if _, found, err := d.GetPublicEventIngestionForSource(ctx, companyUUID, "src", "missing"); err != nil || found {
		t.Fatalf("GetPublicEventIngestionForSource missing = %v, %v", found, err)
	}
	if err := d.CompletePublicEventIngestionForSource(ctx, companyUUID, "src", "missing", "h", journalEntryForEvents(f.accountID)); !errors.Is(err, publicevents.ErrRecordNotFound) {
		t.Fatalf("CompletePublicEventIngestionForSource missing = %v", err)
	}
	if err := d.FailPublicEventIngestionForSource(ctx, companyUUID, "src", "missing", publicevents.FailureClassTerminal, "why"); !errors.Is(err, publicevents.ErrRecordNotFound) {
		t.Fatalf("FailPublicEventIngestionForSource missing = %v", err)
	}

	ingestion := publicevents.Ingestion{
		CompanyID: companyUUID, SourceSystem: "src", IdempotencyKey: "cf-event", EventType: "E",
	}
	if _, claimed, err := d.ClaimPublicEventIngestion(ctx, ingestion); err != nil || !claimed {
		t.Fatalf("ClaimPublicEventIngestion = %v, %v", claimed, err)
	}
	rec, found, err := d.GetPublicEventIngestionForSource(ctx, companyUUID, "src", "cf-event")
	if err != nil || !found || rec.Status != publicevents.StatusStarted {
		t.Fatalf("GetPublicEventIngestionForSource = %+v, %v, %v", rec, found, err)
	}
	if err := d.CompletePublicEventIngestionForSource(ctx, companyUUID, "src", "cf-event", "hash", journalEntryForEvents(f.accountID)); err != nil {
		t.Fatalf("CompletePublicEventIngestionForSource: %v", err)
	}
	rec, _, _ = d.GetPublicEventIngestionForSource(ctx, companyUUID, "src", "cf-event")
	if rec.Status != publicevents.StatusCompleted {
		t.Fatalf("completed ingestion status = %s", rec.Status)
	}
	if _, claimed, err := d.ClaimPublicEventIngestion(ctx, ingestion); err != nil || claimed {
		t.Fatalf("ClaimPublicEventIngestion after completion = %v, %v", claimed, err)
	}

	mapCtx := storage.WithLedgerContext(ctx, "L")
	if _, found, err := d.GetPublicEventAccountMapping(mapCtx, companyUUID, "  E  ", " L "); err != nil || found {
		t.Fatalf("GetPublicEventAccountMapping missing = %v, %v", found, err)
	}
	mapping := publicevents.AccountMapping{
		CompanyID: companyUUID, EventType: " E ", LedgerID: " L ",
		DebitAccountCode: "1000", CreditAccountCode: "4000",
	}
	if err := d.SavePublicEventAccountMapping(mapCtx, mapping); err != nil {
		t.Fatalf("SavePublicEventAccountMapping: %v", err)
	}
	got, found, err := d.GetPublicEventAccountMapping(mapCtx, companyUUID, "E", "L")
	if err != nil || !found || got.DebitAccountCode != "1000" {
		t.Fatalf("GetPublicEventAccountMapping = %+v, %v, %v", got, found, err)
	}
	if err := d.SavePublicEventAccountMapping(ctx, mapping); !errors.Is(err, storage.ErrScopeViolation) {
		t.Fatalf("cross-ledger mapping write = %v; want scope violation", err)
	}
	if _, found, err := d.GetPublicEventAccountMapping(ctx, companyUUID, "E", "L"); err != nil || found {
		t.Fatalf("cross-ledger mapping read = found %v, err %v; want hidden", found, err)
	}
	snapshot, err := d.GetAuditVerificationSnapshot(mapCtx, f.companyID)
	if err != nil || len(snapshot.Logs) < 2 || snapshot.Logs[0].Action != "ledger.created" || snapshot.Logs[len(snapshot.Logs)-1].Action != "event.mapping_saved" {
		t.Fatalf("secondary-ledger mapping audit = %+v, %v; want ledger creation and mapping event", snapshot.Logs, err)
	}
}

func journalEntryForEvents(accountID types.AccountID) journal.JournalEntry {
	entry := p2MemoryEntry(types.NewCompanyID(), types.NewJournalID(), accountID, types.NewJournalEntryID())
	return entry
}
