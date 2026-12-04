package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	publicgovernance "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/governance"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/ledger"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

// cfCancelled returns an already-cancelled context so every adapter method's
// context guard can be exercised without depending on timing.
func cfCancelled(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx
}

func ledgerFilter(companyID types.CompanyID, accountID types.AccountID) ledger.ForeignCurrencyBalanceFilter {
	return ledger.ForeignCurrencyBalanceFilter{CompanyID: companyID, AccountID: accountID}
}

// Every public adapter method that checks ctx.Err() must propagate
// context.Canceled before touching any other state.
func TestCoverageFinalCancelledContextGuards(t *testing.T) {
	ctx := cfCancelled(context.Background())
	d := p2MemoryDriver(t)
	companyID := types.NewCompanyID()
	otherCompanyID := types.NewCompanyID()
	journalID := types.NewJournalID()
	accountID := types.NewAccountID()
	yearID := types.NewFiscalYearID()
	periodID := types.NewFiscalPeriodID()
	entryID := types.NewJournalEntryID()
	centerID := types.NewCostCenterID()
	dimensionID := types.NewProjectID()
	policyID := uuid.New()
	entry := p2MemoryEntry(companyID, journalID, accountID, entryID)
	policy := storage.PolicyVersion{CompanyID: companyID, PolicyID: policyID, Kind: storage.PolicyKindPosting, Version: 1, EffectiveFrom: time.Now().UTC(), Payload: []byte(`{}`)}
	ingestion := publicevents.Ingestion{CompanyID: uuid.UUID(companyID), SourceSystem: "src", IdempotencyKey: "k", EventType: "E"}
	mapping := publicevents.AccountMapping{CompanyID: uuid.UUID(companyID), EventType: "E", LedgerID: "L"}

	cases := []struct {
		name string
		call func() error
	}{
		// masterdata.go
		{"CreateCompany", func() error { return d.CreateCompany(ctx, masterdata.Company{ID: companyID, Code: "CF"}) }},
		{"GetCompany", func() error { _, err := d.GetCompany(ctx, companyID); return err }},
		{"CreateJournal", func() error {
			return d.CreateJournal(ctx, masterdata.Journal{ID: journalID, CompanyID: companyID, Code: "GEN", Name: "GEN"})
		}},
		{"GetJournalByCode", func() error { _, err := d.GetJournalByCode(ctx, companyID, "GEN"); return err }},
		{"GetJournalByID", func() error { _, err := d.GetJournalByID(ctx, companyID, journalID); return err }},
		{"CreateAccount", func() error {
			return d.CreateAccount(ctx, masterdata.Account{ID: accountID, CompanyID: companyID, Code: "1000", Name: "Cash"})
		}},
		{"GetAccount", func() error { _, err := d.GetAccount(ctx, companyID, accountID); return err }},
		{"GetAccountByCode", func() error { _, err := d.GetAccountByCode(ctx, companyID, "1000"); return err }},
		{"HasAccountChildren", func() error { _, err := d.HasAccountChildren(ctx, companyID, accountID); return err }},
		{"CreateFiscalYear", func() error {
			return d.CreateFiscalYear(ctx, masterdata.FiscalYear{ID: yearID, CompanyID: companyID})
		}},
		{"GetFiscalYear", func() error { _, err := d.GetFiscalYear(ctx, companyID, yearID); return err }},
		{"CreateFiscalPeriod", func() error {
			return d.CreateFiscalPeriod(ctx, masterdata.FiscalPeriod{ID: periodID, CompanyID: companyID})
		}},
		{"GetFiscalPeriod", func() error { _, err := d.GetFiscalPeriod(ctx, companyID, periodID); return err }},
		{"GetPeriodForDate", func() error { _, err := d.GetPeriodForDate(ctx, companyID, time.Now()); return err }},
		{"GetPeriodByNumber", func() error { _, err := d.GetPeriodByNumber(ctx, companyID, yearID, 1); return err }},
		{"SaveAccountVersion", func() error {
			return d.SaveAccountVersion(ctx, masterdata.Account{ID: accountID, CompanyID: companyID, EffectiveFrom: time.Now()})
		}},
		{"GetAccountAsOf", func() error { _, err := d.GetAccountAsOf(ctx, companyID, accountID, time.Now()); return err }},
		{"CreateCostCenter", func() error {
			return d.CreateCostCenter(ctx, masterdata.CostCenter{ID: centerID, CompanyID: companyID, Code: "CC", Name: "CC"})
		}},
		{"GetCostCenterForCompany", func() error { _, err := d.GetCostCenterForCompany(ctx, companyID, centerID); return err }},
		{"CreateAnalyticalDimensionValue", func() error {
			return d.CreateAnalyticalDimensionValue(ctx, masterdata.AnalyticalDimensionValue{ID: dimensionID, CompanyID: companyID, Kind: masterdata.DimensionProject, Code: "PRJ", Name: "PRJ"})
		}},
		{"GetAnalyticalDimensionForCompany", func() error {
			_, err := d.GetAnalyticalDimensionForCompany(ctx, companyID, masterdata.DimensionProject, dimensionID.String())
			return err
		}},

		// closing.go
		{"ListAccounts", func() error { _, err := d.ListAccounts(ctx, companyID); return err }},
		{"ListFiscalYears", func() error { _, err := d.ListFiscalYears(ctx, companyID); return err }},
		{"ListFiscalPeriods", func() error { _, err := d.ListFiscalPeriods(ctx, companyID, yearID); return err }},
		{"ListEntriesByDateRange", func() error {
			_, err := d.ListEntriesByDateRange(ctx, companyID, time.Time{}, time.Time{})
			return err
		}},
		{"UpdateFiscalPeriodState", func() error {
			return d.UpdateFiscalPeriodState(ctx, companyID, periodID, masterdata.PeriodSoftClosed, "a", "r")
		}},
		{"UpdateFiscalYearState", func() error {
			return d.UpdateFiscalYearState(ctx, companyID, yearID, masterdata.FiscalYearSoftClosed, "a", "r")
		}},
		{"SaveYearEndCloseRecord", func() error {
			return d.SaveYearEndCloseRecord(ctx, storage.YearEndCloseRecord{CompanyID: companyID, FiscalYearID: yearID})
		}},
		{"GetYearEndCloseRecord", func() error { _, _, err := d.GetYearEndCloseRecord(ctx, companyID, yearID); return err }},

		// driver.go
		{"AppendVersion", func() error { return d.AppendVersion(ctx, policy) }},
		{"ListVersions", func() error { _, err := d.ListVersions(ctx, companyID, storage.PolicyKindPosting); return err }},

		// posting.go
		{"SaveDraft", func() error { return d.SaveDraft(ctx, entry) }},
		{"CancelDraft", func() error { return d.CancelDraft(ctx, entry) }},
		{"GetEntry", func() error { _, err := d.GetEntry(ctx, companyID, entryID); return err }},
		{"NextSequence", func() error { _, err := d.NextSequence(ctx, companyID, journalID); return err }},
		{"CommitPosting", func() error {
			_, err := d.CommitPosting(ctx, storage.PostingCommit{Entry: entry, Operation: storage.OperationPost})
			return err
		}},
		// balances.go
		{"GetAccountBalance", func() error {
			_, err := d.GetAccountBalance(ctx, companyID, accountID, time.Time{}, "USD")
			return err
		}},
		{"GetTransactionBalances", func() error {
			_, err := d.GetTransactionBalances(ctx, ledgerFilter(companyID, accountID))
			return err
		}},

		// audit.go
		{"AppendAudit", func() error {
			return d.AppendAudit(ctx, storage.AuditRecord{CompanyID: companyID})
		}},
		{"AppendAuditLogAtomic", func() error {
			_, err := d.AppendAuditLogAtomic(ctx, publicgovernance.AuditLog{CompanyID: companyID})
			return err
		}},
		{"GetLastAuditLogForCompany", func() error { _, err := d.GetLastAuditLogForCompany(ctx, companyID); return err }},
		{"GetAuditVerificationSnapshot", func() error {
			_, err := d.GetAuditVerificationSnapshot(ctx, companyID)
			return err
		}},
		{"SetExternalAuditCheckpoint", func() error {
			return d.SetExternalAuditCheckpoint(ctx, companyID, publicgovernance.AuditCheckpoint{})
		}},

		// idempotency.go
		{"Claim", func() error {
			_, _, err := d.Claim(ctx, storage.IdempotencyRecord{CompanyID: companyID, Key: "cf"})
			return err
		}},
		{"Lookup", func() error { _, _, err := d.Lookup(ctx, companyID, "cf"); return err }},
		{"Complete", func() error { return d.Complete(ctx, companyID, "cf", "h", entryID, nil) }},
		{"Fail", func() error { return d.Fail(ctx, companyID, "cf", "h", "failed") }},

		// events.go
		{"GetPublicEventIngestionForSource", func() error {
			_, _, err := d.GetPublicEventIngestionForSource(ctx, uuid.UUID(companyID), "src", "k")
			return err
		}},
		{"ClaimPublicEventIngestion", func() error { _, _, err := d.ClaimPublicEventIngestion(ctx, ingestion); return err }},
		{"CompletePublicEventIngestionForSource", func() error {
			return d.CompletePublicEventIngestionForSource(ctx, uuid.UUID(companyID), "src", "k", "h", journal.JournalEntry{})
		}},
		{"FailPublicEventIngestionForSource", func() error {
			return d.FailPublicEventIngestionForSource(ctx, uuid.UUID(companyID), "src", "k", publicevents.FailureClassTransient, "why")
		}},
		{"GetPublicEventAccountMapping", func() error {
			_, _, err := d.GetPublicEventAccountMapping(ctx, uuid.UUID(companyID), "E", "L")
			return err
		}},
		{"SavePublicEventAccountMapping", func() error { return d.SavePublicEventAccountMapping(ctx, mapping) }},

		// locks.go
		{"Lock", func() error { _, err := d.Lock(ctx, "cf", "key"); return err }},
	}

	// IterateAuditLogs checks its ctx inside the iteration loop, so it needs
	// at least one stored log to reach the guard.
	d.governanceAuditLogs[ledgerStateKey{companyID: otherCompanyID, ledgerID: storage.DefaultLedgerID}] = []publicgovernance.AuditLog{{ID: 1, CompanyID: otherCompanyID}}
	cases = append(cases, struct {
		name string
		call func() error
	}{"IterateAuditLogs-cancelled-loop", func() error {
		return d.IterateAuditLogs(ctx, otherCompanyID, func(publicgovernance.AuditLog) error { return nil })
	}})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, context.Canceled) {
				t.Fatalf("%s: error = %v, want context.Canceled", tc.name, err)
			}
		})
	}
}

func TestCoverageFinalNilAdapterAndDriverGuards(t *testing.T) {
	var nilAdapter *Adapter
	if ports := nilAdapter.Ports(); ports.Drafts != nil || ports.Entries != nil || ports.Posting != nil ||
		ports.Sequences != nil || ports.MasterData != nil || ports.Balance != nil || ports.Audit != nil ||
		ports.Idempotency != nil || ports.TxRunner != nil || ports.UOWRunner != nil ||
		ports.Events.Idempotency != nil || ports.Events.Mappings != nil {
		t.Fatalf("nil adapter returned non-empty ports: %+v", ports)
	}
	if caps := nilAdapter.Capabilities(); caps != (storage.AdapterCapabilities{}) {
		t.Fatalf("nil adapter capabilities = %+v", caps)
	}
	if store := nilAdapter.MasterDataStore(); store != nil {
		t.Fatalf("nil adapter master data store = %v", store)
	}
	if driver := nilAdapter.Driver(); driver != nil {
		t.Fatalf("nil adapter driver = %v", driver)
	}
	if err := nilAdapter.Close(); err != nil {
		t.Fatalf("nil adapter close: %v", err)
	}

	empty := &Adapter{}
	if ports := empty.Ports(); ports.Drafts != nil || ports.TxRunner != nil {
		t.Fatalf("adapter without driver returned non-empty ports: %+v", ports)
	}
	if caps := empty.Capabilities(); caps != (storage.AdapterCapabilities{}) {
		t.Fatalf("adapter without driver capabilities = %+v", caps)
	}
	if store := empty.MasterDataStore(); store != nil {
		t.Fatalf("adapter without driver master data store = %v", store)
	}
	if driver := empty.Driver(); driver != nil {
		t.Fatalf("adapter without driver = %v", driver)
	}
	if err := empty.Close(); err != nil {
		t.Fatalf("adapter without driver close: %v", err)
	}

	var nilDriver *Driver
	if err := nilDriver.Close(); err != nil {
		t.Fatalf("nil driver close: %v", err)
	}
}

func TestCoverageFinalTransactionDriverFromForeignScope(t *testing.T) {
	root := p2MemoryDriver(t)
	foreign := p2MemoryDriver(t)
	ctx := context.WithValue(context.Background(), transactionContextKey{}, memoryTransactionScope{
		root: foreign, driver: foreign,
	})
	if got := transactionDriver(ctx, root); got != root {
		t.Fatal("transactionDriver must ignore a transaction scope rooted at another driver")
	}
	matchingScope := context.WithValue(context.Background(), transactionContextKey{}, memoryTransactionScope{
		root: root, driver: foreign,
	})
	if got := transactionDriver(matchingScope, root); got != foreign {
		t.Fatal("transactionDriver did not return the snapshot driver of the active scope")
	}
	if got := transactionDriver(context.Background(), root); got != root {
		t.Fatal("transactionDriver without scope must return the input driver")
	}
}

func TestCoverageFinalCopyMultiLedgerOwnersWithoutSource(t *testing.T) {
	src := p2MemoryDriver(t)
	dst := p2MemoryDriver(t)
	entryID := types.NewJournalEntryID()
	ledgerCtx := storage.WithLedgerContext(context.Background(), "CF-LEDGER")
	dst.setEntryLedger(ledgerCtx, entryID)
	if _, ok := multiLedgerEntryOwners.Load(dst); !ok {
		t.Fatal("expected destination to own an entry before copy")
	}
	copyMultiLedgerOwners(src, dst)
	if _, ok := multiLedgerEntryOwners.Load(dst); ok {
		t.Fatal("copyMultiLedgerOwners should drop destination ownership without a source")
	}
}
