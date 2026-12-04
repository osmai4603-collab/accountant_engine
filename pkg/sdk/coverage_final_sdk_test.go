package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/journal"
	kernelmasterdata "github.com/osmai4603-collab/accountant_engine/internal/kernel/masterdata"
	kernelpolicy "github.com/osmai4603-collab/accountant_engine/internal/kernel/policy"
	"github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

type cfPolicyStore struct {
	listFn   func(context.Context, types.CompanyID, storage.PolicyKind) ([]storage.PolicyVersion, error)
	appendFn func(context.Context, storage.PolicyVersion) error
}

func (s *cfPolicyStore) AppendVersion(ctx context.Context, v storage.PolicyVersion) error {
	if s.appendFn != nil {
		return s.appendFn(ctx, v)
	}
	return nil
}
func (s *cfPolicyStore) ListVersions(ctx context.Context, companyID types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
	if s.listFn != nil {
		return s.listFn(ctx, companyID, kind)
	}
	return nil, nil
}

type cfMasterData struct {
	*p2MasterDataReader
	companyFn     func(context.Context, types.CompanyID) (publicmasterdata.Company, error)
	journalByCode func(context.Context, types.CompanyID, string) (publicmasterdata.Journal, error)
	journalByID   func(context.Context, types.CompanyID, types.JournalID) (kernelmasterdata.Journal, error)
	accountByCode func(context.Context, types.CompanyID, string) (publicmasterdata.Account, error)
}

func (m *cfMasterData) GetCompany(ctx context.Context, id types.CompanyID) (publicmasterdata.Company, error) {
	if m.companyFn != nil {
		return m.companyFn(ctx, id)
	}
	return m.p2MasterDataReader.GetCompany(ctx, id)
}
func (m *cfMasterData) GetJournalByCode(ctx context.Context, companyID types.CompanyID, code string) (publicmasterdata.Journal, error) {
	if m.journalByCode != nil {
		return m.journalByCode(ctx, companyID, code)
	}
	return m.p2MasterDataReader.GetJournalByCode(ctx, companyID, code)
}
func (m *cfMasterData) GetJournalByID(ctx context.Context, companyID types.CompanyID, journalID types.JournalID) (kernelmasterdata.Journal, error) {
	if m.journalByID != nil {
		return m.journalByID(ctx, companyID, journalID)
	}
	return m.p2MasterDataReader.GetJournalByID(ctx, companyID, journalID)
}
func (m *cfMasterData) GetAccountByCode(ctx context.Context, companyID types.CompanyID, code string) (publicmasterdata.Account, error) {
	if m.accountByCode != nil {
		return m.accountByCode(ctx, companyID, code)
	}
	return m.p2MasterDataReader.GetAccountByCode(ctx, companyID, code)
}
func (m *cfMasterData) GetAccount(ctx context.Context, companyID types.CompanyID, id types.AccountID) (publicmasterdata.Account, error) {
	return publicmasterdata.Account{ID: id, CompanyID: companyID, Code: "1000", Currency: "USD"}, nil
}
func (m *cfMasterData) HasAccountChildren(context.Context, types.CompanyID, types.AccountID) (bool, error) {
	return false, nil
}
func (m *cfMasterData) GetFiscalYear(context.Context, types.CompanyID, types.FiscalYearID) (publicmasterdata.FiscalYear, error) {
	return publicmasterdata.FiscalYear{}, nil
}
func (m *cfMasterData) GetPeriodForDate(context.Context, types.CompanyID, time.Time) (publicmasterdata.FiscalPeriod, error) {
	return publicmasterdata.FiscalPeriod{}, nil
}

type cfDraftStore struct {
	saveErr   error
	cancelErr error
	saved     []journal.JournalEntry
	canceled  []journal.JournalEntry
}

func (s *cfDraftStore) SaveDraft(_ context.Context, e journal.JournalEntry) error {
	s.saved = append(s.saved, e)
	return s.saveErr
}
func (s *cfDraftStore) CancelDraft(_ context.Context, e journal.JournalEntry) error {
	s.canceled = append(s.canceled, e)
	return s.cancelErr
}

type cfEntryReader struct {
	getFn func(context.Context, types.CompanyID, types.JournalEntryID) (journal.JournalEntry, error)
}

func (r *cfEntryReader) GetEntry(ctx context.Context, companyID types.CompanyID, entryID types.JournalEntryID) (journal.JournalEntry, error) {
	if r.getFn != nil {
		return r.getFn(ctx, companyID, entryID)
	}
	return journal.JournalEntry{}, storage.ErrEntryNotFound
}

type cfIdemLookup struct {
	lookupFn func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error)
}

func (s *cfIdemLookup) Lookup(ctx context.Context, companyID types.CompanyID, key string) (storage.IdempotencyRecord, bool, error) {
	if s.lookupFn != nil {
		return s.lookupFn(ctx, companyID, key)
	}
	return storage.IdempotencyRecord{}, false, nil
}

type cfAudit struct{ records []storage.AuditRecord }

func (a *cfAudit) AppendAudit(_ context.Context, r storage.AuditRecord) error {
	a.records = append(a.records, r)
	return nil
}

type cfIdemStore struct {
	lookupFn func(context.Context, types.CompanyID, string) (storage.IdempotencyRecord, bool, error)
}

func (s *cfIdemStore) Lookup(ctx context.Context, companyID types.CompanyID, key string) (storage.IdempotencyRecord, bool, error) {
	if s.lookupFn != nil {
		return s.lookupFn(ctx, companyID, key)
	}
	return storage.IdempotencyRecord{}, false, nil
}
func (s *cfIdemStore) Claim(context.Context, storage.IdempotencyRecord) (storage.IdempotencyRecord, bool, error) {
	return storage.IdempotencyRecord{}, true, nil
}
func (s *cfIdemStore) Complete(context.Context, types.CompanyID, string, string, types.JournalEntryID, []byte) error {
	return nil
}
func (s *cfIdemStore) Fail(context.Context, types.CompanyID, string, string, string) error {
	return nil
}

func cfPolicyVersions(companyID types.CompanyID) (postingV, currencyV []storage.PolicyVersion) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	postPayload, _ := json.Marshal(storage.PostingPolicyPayload{})
	curPayload, _ := json.Marshal(storage.CurrencyPolicyPayload{FunctionalCurrency: "USD", PresentationCurrency: "USD", RoundingMethod: "bankers", AllowedCurrencies: []string{"USD"}})
	postingV = []storage.PolicyVersion{{CompanyID: companyID, PolicyID: uuid.New(), Kind: storage.PolicyKindPosting, Version: 1, EffectiveFrom: now, Payload: postPayload}}
	currencyV = []storage.PolicyVersion{{CompanyID: companyID, PolicyID: uuid.New(), Kind: storage.PolicyKindCurrency, Version: 1, EffectiveFrom: now, Payload: curPayload}}
	return
}

func TestCoverageFinalPolicyStoreBranches(t *testing.T) {
	ctx := context.Background()
	companyID := types.NewCompanyID()
	app := &applicationService{
		policyEngine:         kernelpolicy.NewPolicyEngine(),
		policiesLoaded:       map[types.CompanyID]bool{},
		policyLocks:          map[types.CompanyID]*sync.Mutex{},
		policyLoadedAt:       map[types.CompanyID]time.Time{},
		policyVersionDigests: map[types.CompanyID]string{},
		syntheticPolicies:    map[types.CompanyID]bool{},
	}
	// no store configured
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, false); err == nil {
		t.Fatal("expected no store error")
	}

	postingV, currencyV := cfPolicyVersions(companyID)
	store := &cfPolicyStore{listFn: func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return postingV, nil
		}
		return currencyV, nil
	}}
	app.policyStore = store
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, false); err != nil {
		t.Fatalf("load: %v", err)
	}
	// cached path
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, false); err != nil {
		t.Fatalf("cached: %v", err)
	}
	// force refresh with same digest
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); err != nil {
		t.Fatalf("refresh same digest: %v", err)
	}
	if _, ok := app.policyLoadedAt[companyID]; !ok {
		t.Fatal("expected loadedAt set")
	}

	// list posting error
	store.listFn = func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return nil, errors.New("list posting fail")
		}
		return currencyV, nil
	}
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); err == nil {
		t.Fatal("expected posting list error")
	}
	// list currency error
	store.listFn = func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return postingV, nil
		}
		return nil, errors.New("list currency fail")
	}
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); err == nil {
		t.Fatal("expected currency list error")
	}
	// no versions
	store.listFn = func(context.Context, types.CompanyID, storage.PolicyKind) ([]storage.PolicyVersion, error) {
		return nil, nil
	}
	app.policiesLoaded[companyID] = true
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); !errors.Is(err, errNoVersionedPolicies) {
		t.Fatalf("expected no versioned policies, got %v", err)
	}
	if app.policiesLoaded[companyID] {
		t.Fatal("expected loaded cleared")
	}

	// invalid posting payload
	badPosting := []storage.PolicyVersion{{CompanyID: companyID, PolicyID: uuid.New(), Kind: storage.PolicyKindPosting, Version: 1, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Payload: []byte("{")}}
	store.listFn = func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return badPosting, nil
		}
		return currencyV, nil
	}
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); err == nil {
		t.Fatal("expected bad posting payload error")
	}

	// invalid currency payload
	badCurrency := []storage.PolicyVersion{{CompanyID: companyID, PolicyID: uuid.New(), Kind: storage.PolicyKindCurrency, Version: 1, EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Payload: []byte("{")}}
	store.listFn = func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return postingV, nil
		}
		return badCurrency, nil
	}
	if err := app.loadVersionedPoliciesLocked(ctx, companyID, true); err == nil {
		t.Fatal("expected bad currency payload error")
	}

	// TTL refresh path
	store.listFn = func(_ context.Context, _ types.CompanyID, kind storage.PolicyKind) ([]storage.PolicyVersion, error) {
		if kind == storage.PolicyKindPosting {
			return postingV, nil
		}
		return currencyV, nil
	}
	app.config.PolicyCacheTTL = time.Millisecond
	app.policiesLoaded[companyID] = true
	app.policyLoadedAt[companyID] = time.Now().Add(-time.Hour)
	if err := app.loadVersionedPolicies(ctx, companyID); err != nil {
		t.Fatalf("ttl refresh: %v", err)
	}

	// ensureVersionedPoliciesIsEffective errors
	if err := app.ensureVersionedPoliciesIsEffective(companyID, time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("expected policy not effective error")
	}
	// currency missing: create app with only posting
	app2 := &applicationService{policyEngine: kernelpolicy.NewPolicyEngine()}
	if err := app2.policyEngine.SetPolicy(kernelpolicy.PostingPolicy{CompanyID: companyID, EffectiveDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	if err := app2.ensureVersionedPoliciesIsEffective(companyID, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("expected missing currency policy error")
	}
}
