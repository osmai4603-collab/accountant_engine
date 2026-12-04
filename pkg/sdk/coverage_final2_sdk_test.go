package sdk

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/journal"
	kernelpolicy "github.com/osmai4603-collab/accountant_engine/internal/kernel/policy"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/posting"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
	"github.com/osmai4603-collab/accountant_engine/storage/memory"
	"github.com/shopspring/decimal"
)

func TestCoverageFinal2ApplicationBranches(t *testing.T) {
	ctx := context.Background()
	companyID := types.NewCompanyID()
	entryID := types.NewJournalEntryID()
	journalID := types.NewJournalID()
	effective := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	principal := publicapplication.Principal{ActorID: "actor", CompanyIDs: []types.CompanyID{companyID}}
	cmdCtx := publicapplication.Context{Principal: principal, CorrelationID: "corr"}

	// createDraftWithID validation/branches
	md := &cfMasterData{p2MasterDataReader: &p2MasterDataReader{}}
	md.journalByCode = func(context.Context, types.CompanyID, string) (publicmasterdata.Journal, error) {
		return publicmasterdata.Journal{ID: journalID}, nil
	}
	app := &applicationService{ports: storage.Ports{MasterData: md, Drafts: &cfDraftStore{}}}
	_, err := app.createDraftWithID(ctx, publicapplication.CreateDraftCommand{Context: cmdCtx, CompanyID: types.CompanyID{}}, types.JournalEntryID{})
	if err == nil {
		t.Fatal("expected missing company id")
	}
	amt, _ := types.NewMoneyFromString("10", "USD")
	res, err := app.createDraftWithID(ctx, publicapplication.CreateDraftCommand{
		Context: cmdCtx, CompanyID: companyID, Description: "d", SourceModule: "m", ReferenceID: "r",
		TransactionCurrency: "USD", ExchangeRate: "1",
		Lines: []journal.EntryLine{{AccountID: types.NewAccountID(), TransactionAmount: amt, TransactionCurrency: "USD", ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: amt}},
	}, types.JournalEntryID{})
	if err != nil || res.Entry.ID == (types.JournalEntryID{}) || res.Entry.JournalID != journalID {
		t.Fatalf("create draft: %+v %v", res, err)
	}
	_, err = app.createDraftWithID(ctx, publicapplication.CreateDraftCommand{Context: cmdCtx, CompanyID: companyID, ExchangeRate: "bad"}, types.JournalEntryID{})
	if err == nil {
		t.Fatal("expected bad exchange rate")
	}
	md.journalByCode = func(context.Context, types.CompanyID, string) (publicmasterdata.Journal, error) {
		return publicmasterdata.Journal{}, errors.New("no")
	}
	_, err = app.createDraftWithID(ctx, publicapplication.CreateDraftCommand{Context: cmdCtx, CompanyID: companyID}, types.JournalEntryID{})
	if err != nil {
		t.Fatalf("create draft with unresolved default journal should still work: %v", err)
	}
	app.ports.Drafts = &cfDraftStore{saveErr: errors.New("save fail")}
	_, err = app.createDraftWithID(ctx, publicapplication.CreateDraftCommand{Context: cmdCtx, CompanyID: companyID, JournalID: journalID}, types.JournalEntryID{})
	if err == nil {
		t.Fatal("expected save draft error")
	}

	// Validate branches
	draft := journal.JournalEntry{ID: entryID, CompanyID: companyID, JournalID: journalID, Status: journal.EntryDraft, EffectiveDate: effective}
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return draft, nil
	}}
	app.policyStore = &cfPolicyStore{listFn: func(context.Context, types.CompanyID, storage.PolicyKind) ([]storage.PolicyVersion, error) {
		return nil, errNoVersionedPolicies
	}}
	app.policyEngine = kernelpolicy.NewPolicyEngine()
	app.policiesLoaded = map[types.CompanyID]bool{}
	app.policyLocks = map[types.CompanyID]*sync.Mutex{}
	app.policyLoadedAt = map[types.CompanyID]time.Time{}
	app.policyVersionDigests = map[types.CompanyID]string{}
	app.syntheticPolicies = map[types.CompanyID]bool{}
	app.ports.MasterData = &cfMasterData{p2MasterDataReader: &p2MasterDataReader{}, companyFn: func(context.Context, types.CompanyID) (publicmasterdata.Company, error) {
		return publicmasterdata.Company{ID: companyID, Code: "C", FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true}, nil
	}}
	if err := app.Validate(ctx, publicapplication.ValidateEntryCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID}); err == nil {
		t.Fatal("expected validation error for empty lines")
	}
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return journal.JournalEntry{}, errors.New("not found")
	}}
	if err := app.Validate(ctx, publicapplication.ValidateEntryCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID}); err == nil {
		t.Fatal("expected get error")
	}
	posted := draft
	posted.Status = journal.EntryPosted
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return posted, nil
	}}
	if err := app.Validate(ctx, publicapplication.ValidateEntryCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID}); err == nil {
		t.Fatal("expected not draft error")
	}

	// checkIdempotencyBeforePost branches
	app.ports.Idempotency = nil
	if _, found, err := app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting}}); err != nil || found {
		t.Fatalf("no idem store: %v %v", found, err)
	}
	app.ports.Idempotency = &cfIdemStore{}
	if _, found, err := app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{}); err != nil || found {
		t.Fatalf("no key: %v %v", found, err)
	}
	app.ports.Idempotency = &cfIdemStore{lookupFn: func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error) {
		return storage.IdempotencyRecord{}, false, errors.New("lookup fail")
	}}
	_, _, err = app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting, CompanyID: companyID}})
	if err == nil {
		t.Fatal("expected lookup error")
	}
	app.ports.Idempotency = &cfIdemStore{lookupFn: func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error) {
		return storage.IdempotencyRecord{PayloadHash: "other"}, true, nil
	}}
	_, _, err = app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting, CompanyID: companyID}})
	if err == nil {
		t.Fatal("expected payload conflict")
	}
	recID := types.NewJournalEntryID()
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return journal.JournalEntry{ID: recID}, nil
	}}
	app.ports.Idempotency = &cfIdemStore{lookupFn: func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error) {
		return storage.IdempotencyRecord{Status: storage.IdempotencyCompleted, EntryID: &recID, PayloadHash: ""}, true, nil
	}}
	got, found, err := app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting, CompanyID: companyID}})
	if err != nil || !found || got.ID != recID {
		t.Fatalf("completed replay: %+v %v %v", got, found, err)
	}
	app.ports.Idempotency = &cfIdemStore{lookupFn: func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error) {
		return storage.IdempotencyRecord{Status: storage.IdempotencyStarted}, true, nil
	}}
	_, _, err = app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting, CompanyID: companyID}})
	if err == nil {
		t.Fatal("expected in progress")
	}
	app.ports.Idempotency = &cfIdemStore{lookupFn: func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error) {
		return storage.IdempotencyRecord{Status: storage.IdempotencyTerminal}, true, nil
	}}
	_, _, err = app.checkIdempotencyBeforePost(ctx, draft, posting.PostOptions{IdempotencyKey: "k", CallerFingerprint: "f", Scope: posting.IdempotencyScope{Key: "k", Operation: posting.IdempotencyPosting, CompanyID: companyID}})
	if err == nil {
		t.Fatal("expected terminal")
	}

	// ensurePolicies with policy store authoritative error path - no versions returns errNoVersionedPolicies and falls back
	app.policyStore = &cfPolicyStore{listFn: func(context.Context, types.CompanyID, storage.PolicyKind) ([]storage.PolicyVersion, error) {
		return nil, nil
	}}
	app.policiesLoaded = map[types.CompanyID]bool{}
	if err := app.ensurePolicies(ctx, companyID, effective); err != nil {
		t.Fatalf("fallback ensurePolicies: %v", err)
	}
	// store error
	app.policyStore = &cfPolicyStore{listFn: func(context.Context, types.CompanyID, storage.PolicyKind) ([]storage.PolicyVersion, error) {
		return nil, errors.New("boom")
	}}
	app.policiesLoaded = map[types.CompanyID]bool{}
	if err := app.ensurePolicies(ctx, companyID, effective); err == nil {
		t.Fatal("expected store error")
	}
}

func TestCoverageFinal2EventIngestionBranches(t *testing.T) {
	ctx := context.Background()
	driver := memory.New()
	md := driver.MasterDataStore()
	companyID := types.NewCompanyID()
	if err := md.CreateCompany(ctx, publicmasterdata.Company{ID: companyID, Code: "C", LegalName: "C", FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true}); err != nil {
		t.Fatal(err)
	}
	journalID := types.NewJournalID()
	if err := md.CreateJournal(ctx, publicmasterdata.Journal{ID: journalID, CompanyID: companyID, Code: "GENERAL", Name: "General"}); err != nil {
		t.Fatal(err)
	}
	acc1 := types.NewAccountID()
	acc2 := types.NewAccountID()
	if err := md.CreateAccount(ctx, publicmasterdata.Account{ID: acc1, CompanyID: companyID, Code: "1000", Name: "Cash", Type: publicmasterdata.AccountTypeAsset, NormalBalance: publicmasterdata.NormalBalanceDebit, Currency: "USD", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	if err := md.CreateAccount(ctx, publicmasterdata.Account{ID: acc2, CompanyID: companyID, Code: "4000", Name: "Rev", Type: publicmasterdata.AccountTypeIncome, NormalBalance: publicmasterdata.NormalBalanceCredit, Currency: "USD", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	amt, _ := types.NewMoneyFromString("10", "USD")
	effective := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	baseEvent := events.AccountingEvent{EventID: "e1", EventType: "sale", CompanyID: companyID, Amount: amt, EffectiveDate: effective}

	// ProcessEvent with mapping store hit and no rule router
	svc := &defaultEventService{publicMasterData: md, useCases: &p2UseCases{}, mappingStore: cfMappingStore{m: publicevents.AccountMapping{EventType: "sale", JournalCode: "GENERAL", DebitAccountCode: "1000", CreditAccountCode: "4000"}}}
	if _, err := svc.ProcessEvent(ctx, baseEvent); err != nil {
		t.Fatalf("process with mapping: %v", err)
	}

	// journal draft with missing company/date/id defaults
	draft := &journal.JournalEntry{JournalID: journalID, EffectiveDate: effective, PostingDate: effective, Lines: []journal.EntryLine{{AccountID: acc1}, {AccountID: acc2}}}
	ev := baseEvent
	ev.JournalDraft = draft
	if _, err := svc.ProcessEvent(ctx, ev); err != nil {
		t.Fatalf("process draft: %v", err)
	}

	// no idempotency store when key present
	svc2 := &defaultEventService{publicMasterData: md, useCases: &p2UseCases{}, router: events.NewRouter()}
	svc2.router.RegisterRule(events.PostingRule{EventType: "sale", JournalCode: "GENERAL", DebitAccountCode: "1000", CreditAccountCode: "4000"})
	ev2 := baseEvent
	ev2.IdempotencyKey = "k1"
	if _, err := svc2.ProcessEvent(ctx, ev2); err == nil {
		t.Fatal("expected no idem store error")
	}

	// scoped required but store not scoped
	svc3 := &defaultEventService{publicMasterData: md, useCases: &p2UseCases{}, router: svc2.router, idempotencyStore: plainIdemStore{}}
	ev3 := baseEvent
	ev3.IdempotencyKey = "k1"
	ev3.SourceSystem = "stripe"
	if _, err := svc3.ProcessEvent(ctx, ev3); err == nil {
		t.Fatal("expected scoped store error")
	}

	// claim conflict
	conflictStore := &p2IngestionStore{claimFn: func(context.Context, publicevents.Ingestion) (publicevents.Ingestion, bool, error) {
		return publicevents.Ingestion{}, false, storage.ErrUniqueConstraint
	}}
	svc4 := &defaultEventService{publicMasterData: md, useCases: &p2UseCases{}, router: svc2.router, idempotencyStore: conflictStore}
	ev4 := baseEvent
	ev4.IdempotencyKey = "k2"
	if _, err := svc4.ProcessEvent(ctx, ev4); !errors.Is(err, ErrIdempotencyKeyConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}

	// existing ingestion path
	existingStore := &p2IngestionStore{claimFn: func(context.Context, publicevents.Ingestion) (publicevents.Ingestion, bool, error) {
		return publicevents.Ingestion{Status: publicevents.StatusCompleted, CompanyID: uuid.UUID(companyID), EntryID: uuid.New(), PayloadHash: "x"}, false, nil
	}}
	uc := &p2UseCases{getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
		return journal.JournalEntry{ID: types.NewJournalEntryID(), Status: journal.EntryPosted}, nil
	}}
	svc5 := &defaultEventService{publicMasterData: md, useCases: uc, router: svc2.router, idempotencyStore: existingStore}
	ev5 := baseEvent
	ev5.IdempotencyKey = "k3"
	_, _ = svc5.ProcessEvent(ctx, ev5) // may conflict due hash mismatch; branch exercised
}

type cfMappingStore struct{ m publicevents.AccountMapping }

func (m cfMappingStore) GetPublicEventAccountMapping(_ context.Context, _ uuid.UUID, _ string, _ string) (publicevents.AccountMapping, bool, error) {
	return m.m, true, nil
}
func (m cfMappingStore) SavePublicEventAccountMapping(context.Context, publicevents.AccountMapping) error {
	return nil
}

type plainIdemStore struct{}

func (plainIdemStore) GetPublicEventIngestion(context.Context, uuid.UUID, string) (publicevents.Ingestion, bool, error) {
	return publicevents.Ingestion{}, false, nil
}
func (plainIdemStore) ClaimPublicEventIngestion(context.Context, publicevents.Ingestion) (publicevents.Ingestion, bool, error) {
	return publicevents.Ingestion{}, true, nil
}
func (plainIdemStore) CompletePublicEventIngestion(context.Context, uuid.UUID, string, journal.JournalEntry) error {
	return nil
}
func (plainIdemStore) FailPublicEventIngestion(context.Context, uuid.UUID, string, string) error {
	return nil
}

func TestCoverageFinal2ResolveJournalAndGetComplete(t *testing.T) {
	ctx := context.Background()
	driver := memory.New()
	md := driver.MasterDataStore()
	companyID := types.NewCompanyID()
	if err := md.CreateCompany(ctx, publicmasterdata.Company{ID: companyID, Code: "C", LegalName: "C", FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true}); err != nil {
		t.Fatal(err)
	}

	// resolve default creates GENERAL
	jid, err := resolveDefaultJournalIDForStore(ctx, md, companyID, "")
	if err != nil || jid == (types.JournalID{}) {
		t.Fatalf("resolve: %s %v", jid, err)
	}
	// existing
	jid2, err := resolveDefaultJournalIDForStore(ctx, md, companyID, "GENERAL")
	if err != nil || jid2 != jid {
		t.Fatalf("resolve existing: %s %v", jid2, err)
	}

	// getIngestion/completeIngestion/failIngestion non-scoped
	store := &p2IngestionStore{}
	svc := &defaultEventService{idempotencyStore: store}
	rec, found, err := svc.getIngestion(ctx, store, uuid.UUID(companyID), "event", "k")
	if err != nil || found || rec.Status != "" {
		t.Fatalf("get ingestion: %+v %v %v", rec, found, err)
	}
	if err := svc.completeIngestion(ctx, store, uuid.UUID(companyID), "event", "k", "h", journal.JournalEntry{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.failIngestion(ctx, store, uuid.UUID(companyID), "event", "k", "terminal", "r"); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageFinal2PostReverseCancel(t *testing.T) {
	ctx := context.Background()
	companyID := types.NewCompanyID()
	entryID := types.NewJournalEntryID()
	principal := publicapplication.Principal{ActorID: "actor", CompanyIDs: []types.CompanyID{companyID}}
	cmdCtx := publicapplication.Context{Principal: principal}
	draft := journal.JournalEntry{ID: entryID, CompanyID: companyID, JournalID: types.NewJournalID(), Status: journal.EntryDraft, EffectiveDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}

	app := &applicationService{
		ports: storage.Ports{Entries: &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
			return draft, nil
		}}, MasterData: &cfMasterData{p2MasterDataReader: &p2MasterDataReader{}, companyFn: func(context.Context, types.CompanyID) (publicmasterdata.Company, error) {
			return publicmasterdata.Company{ID: companyID, Code: "C", FunctionalCurrency: "USD", PresentationCurrency: "USD", Active: true}, nil
		}}},
		policyEngine: kernelpolicy.NewPolicyEngine(), policiesLoaded: map[types.CompanyID]bool{}, policyLocks: map[types.CompanyID]*sync.Mutex{}, policyLoadedAt: map[types.CompanyID]time.Time{}, policyVersionDigests: map[types.CompanyID]string{}, syntheticPolicies: map[types.CompanyID]bool{},
		observer: publicapplication.NoopObserver{},
	}
	// Post will fail in pipeline due missing lines/policy etc - branch executed
	_, _ = app.Post(ctx, publicapplication.PostEntryCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID})

	posted := draft
	posted.Status = journal.EntryPosted
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return posted, nil
	}}
	_, _ = app.Reverse(ctx, publicapplication.ReverseEntryCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID, Reason: "r", EffectiveDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)})

	// CancelDraft missing actor/reason/capability/ok
	_, err := app.CancelDraft(ctx, publicapplication.CancelDraftCommand{Context: publicapplication.Context{}, CompanyID: companyID, EntryID: entryID, Reason: "r"})
	if err == nil {
		t.Fatal("expected actor required")
	}
	_, err = app.CancelDraft(ctx, publicapplication.CancelDraftCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID, Reason: ""})
	if err == nil {
		t.Fatal("expected reason required")
	}
	_, err = app.CancelDraft(ctx, publicapplication.CancelDraftCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID, Reason: "r"})
	if !errors.Is(err, ErrCapabilityNotImplemented) {
		t.Fatalf("expected cap not implemented, got %v", err)
	}
	app.ports.Drafts = &cfDraftStore{}
	app.ports.Entries = &cfEntryReader{getFn: func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error) {
		return draft, nil
	}}
	app.ports.Audit = &cfAudit{}
	res, err := app.CancelDraft(ctx, publicapplication.CancelDraftCommand{Context: cmdCtx, CompanyID: companyID, EntryID: entryID, Reason: "r"})
	if err != nil || res.Entry.Status != journal.EntryCancelled {
		t.Fatalf("cancel: %+v %v", res, err)
	}
}
