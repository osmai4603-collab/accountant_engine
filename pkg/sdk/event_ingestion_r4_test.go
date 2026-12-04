package sdk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
)

// Implements IdempotencyStore + ClassifiedIdempotencyStore only.
type r4ClassifiedStore struct {
	publicevents.IdempotencyStore // nil; only the optional method is exercised
	calls                         int
	source, key, class, reason    string
	err                           error
}

func (s *r4ClassifiedStore) FailPublicEventIngestionClassified(
	_ context.Context, _ uuid.UUID, source, key, class, reason string,
) error {
	s.calls++
	s.source, s.key, s.class, s.reason = source, key, class, reason
	return s.err
}

// Implements IdempotencyStore + ScopedIdempotencyStore, but NOT ClassifiedIdempotencyStore.
type r4ScopedOnlyStore struct {
	publicevents.ScopedIdempotencyStore // nil; overridden method below is the only one used
	calls                               int
	source, key, class, reason          string
	err                                 error
}

func (s *r4ScopedOnlyStore) FailPublicEventIngestionForSource(
	_ context.Context, _ uuid.UUID, source, key, class, reason string,
) error {
	s.calls++
	s.source, s.key, s.class, s.reason = source, key, class, reason
	return s.err
}

// Implements only the stable IdempotencyStore port.
type r4PlainStore struct {
	publicevents.IdempotencyStore
	calls       int
	key, reason string
	err         error
}

func (s *r4PlainStore) FailPublicEventIngestion(
	_ context.Context, _ uuid.UUID, key, reason string,
) error {
	s.calls++
	s.key, s.reason = key, reason
	return s.err
}

func TestR4FailIngestionDispatch(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	svc := &defaultEventService{}
	sentinel := errors.New("store failed")

	classified := &r4ClassifiedStore{}
	if err := svc.failIngestion(ctx, classified, companyID,
		"stripe", "key-1", publicevents.FailureClassTerminal, "bad request"); err != nil {
		t.Fatalf("classified: %v", err)
	}
	if classified.calls != 1 || classified.source != "stripe" || classified.key != "key-1" ||
		classified.class != publicevents.FailureClassTerminal || classified.reason != "bad request" {
		t.Fatalf("classified args = %+v", classified)
	}

	scoped := &r4ScopedOnlyStore{}
	if err := svc.failIngestion(ctx, scoped, companyID,
		"stripe", "key-2", publicevents.FailureClassTransient, "retry"); err != nil {
		t.Fatalf("scoped: %v", err)
	}
	if scoped.calls != 1 || scoped.source != "stripe" || scoped.key != "key-2" ||
		scoped.class != publicevents.FailureClassTransient || scoped.reason != "retry" {
		t.Fatalf("scoped args = %+v", scoped)
	}

	plain := &r4PlainStore{}
	if err := svc.failIngestion(ctx, plain, companyID,
		"event", "key-3", publicevents.FailureClassTransient, "fallback"); err != nil {
		t.Fatalf("plain: %v", err)
	}
	if plain.calls != 1 || plain.key != "key-3" || plain.reason != "fallback" {
		t.Fatalf("plain args = %+v", plain)
	}

	// Every dispatch path returns the store error verbatim.
	scoped.err = sentinel
	if err := svc.failIngestion(ctx, scoped, companyID, "event", "key-4", "", "x"); !errors.Is(err, sentinel) {
		t.Fatalf("scoped error = %v", err)
	}
	plain.err = sentinel
	if err := svc.failIngestion(ctx, plain, companyID, "event", "key-5", "", "x"); !errors.Is(err, sentinel) {
		t.Fatalf("plain error = %v", err)
	}
}

func TestR4HandleExistingStartedBranch(t *testing.T) {
	ctx := context.Background()
	companyID := p2CompanyID()
	companyUUID := uuid.UUID(companyID)
	postedID := types.NewJournalEntryID()
	posted := p2PostedEntry(companyID, postedID)
	requestContext := publicapplication.Context{IdempotencyKey: "key", SourceSystem: "event"}
	entry := journal.JournalEntry{CompanyID: companyID}
	const hash = "payload-hash"

	newSvc := func(store *p2IngestionStore, uc *p2UseCases) *defaultEventService {
		return &defaultEventService{
			idempotencyStore: store,
			useCases:         uc,
			waitTimeout:      200 * time.Millisecond,
			waitInterval:     time.Millisecond,
		}
	}
	started := publicevents.Ingestion{Status: publicevents.StatusStarted}

	t.Run("wait returns completed record", func(t *testing.T) {
		store := &p2IngestionStore{}
		store.scopedGetFn = func(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
			return publicevents.Ingestion{
				CompanyID: companyUUID, Status: publicevents.StatusCompleted,
				PayloadHash: hash, EntryID: uuid.UUID(postedID),
			}, true, nil
		}
		uc := &p2UseCases{getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
			return posted, nil
		}}
		got, err := newSvc(store, uc).handleExistingIngestion(
			ctx, store, companyUUID, "event", "key", hash, started, entry, requestContext)
		if err != nil || got.ID != postedID {
			t.Fatalf("completed wait result = %+v %v", got, err)
		}
	})

	t.Run("hash mismatch after wait", func(t *testing.T) {
		store := &p2IngestionStore{}
		store.scopedGetFn = func(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
			return publicevents.Ingestion{Status: publicevents.StatusCompleted, PayloadHash: "other"}, true, nil
		}
		_, err := newSvc(store, &p2UseCases{}).handleExistingIngestion(
			ctx, store, companyUUID, "event", "key", hash, started, entry, requestContext)
		if !errors.Is(err, ErrIdempotencyKeyConflict) || !errors.Is(err, publicapplication.ErrConflict) {
			t.Fatalf("hash conflict = %v", err)
		}
	})

	t.Run("wait returns terminal failure", func(t *testing.T) {
		store := &p2IngestionStore{}
		store.scopedGetFn = func(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
			return publicevents.Ingestion{
				Status: publicevents.StatusTerminalFailure, FailureReason: "stop",
			}, true, nil
		}
		_, err := newSvc(store, &p2UseCases{}).handleExistingIngestion(
			ctx, store, companyUUID, "event", "key", hash, started, entry, requestContext)
		if !errors.Is(err, ErrIdempotencyTerminalFailure) {
			t.Fatalf("terminal wait result = %v", err)
		}
	})

	t.Run("wait lookup error is propagated", func(t *testing.T) {
		lookupErr := errors.New("lookup unavailable")
		store := &p2IngestionStore{}
		store.scopedGetFn = func(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
			return publicevents.Ingestion{}, false, lookupErr
		}
		_, err := newSvc(store, &p2UseCases{}).handleExistingIngestion(
			ctx, store, companyUUID, "event", "key", hash, started, entry, requestContext)
		if !errors.Is(err, lookupErr) {
			t.Fatalf("wait error = %v", err)
		}
	})

	t.Run("wait times out and falls through to recovery", func(t *testing.T) {
		store := &p2IngestionStore{}
		store.scopedGetFn = func(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
			return publicevents.Ingestion{}, false, nil
		}
		completedCalls := 0
		store.scopedComplete = func(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
			completedCalls++
			return nil
		}
		uc := &p2UseCases{getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
			return posted, nil
		}}
		svc := newSvc(store, uc)
		svc.waitTimeout, svc.waitInterval = 10*time.Millisecond, time.Millisecond

		recovering := publicevents.Ingestion{Status: publicevents.StatusStarted, EntryID: uuid.UUID(postedID)}
		got, err := svc.handleExistingIngestion(
			ctx, store, companyUUID, "event", "key", hash, recovering, entry, requestContext)
		if err != nil || got.ID != postedID || completedCalls != 1 {
			t.Fatalf("recovered wait result = %+v %v; completes=%d", got, err, completedCalls)
		}
	})
}

func TestR4RecoverStartedRemainingBranches(t *testing.T) {
	ctx := context.Background()
	companyID := p2CompanyID()
	companyUUID := uuid.UUID(companyID)
	postedID := types.NewJournalEntryID()
	posted := p2PostedEntry(companyID, postedID)
	requestContext := publicapplication.Context{IdempotencyKey: "key", SourceSystem: "event"}
	entry := journal.JournalEntry{CompanyID: companyID}
	const hash = "payload-hash"
	started := publicevents.Ingestion{Status: publicevents.StatusStarted}

	t.Run("entry snapshot overrides entry id", func(t *testing.T) {
		altID := types.NewJournalEntryID()
		var gotQuery publicapplication.GetEntryQuery
		uc := &p2UseCases{getFn: func(_ context.Context, q publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
			gotQuery = q
			return posted, nil
		}}
		store := &p2IngestionStore{}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := publicevents.Ingestion{
			EntryID: uuid.UUID(postedID),
			Entry:   journal.JournalEntry{ID: altID, CompanyID: companyID, Status: journal.EntryDraft},
		}
		got, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if err != nil || got.ID != postedID || gotQuery.EntryID != altID {
			t.Fatalf("snapshot recovery = %+v %v; query=%+v", got, err, gotQuery)
		}
	})

	t.Run("complete error after initial recovery", func(t *testing.T) {
		sentinel := errors.New("complete failed")
		store := &p2IngestionStore{scopedComplete: func(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
			return sentinel
		}}
		uc := &p2UseCases{getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
			return posted, nil
		}}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(postedID)
		_, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if !errors.Is(err, sentinel) {
			t.Fatalf("complete error = %v", err)
		}
	})

	t.Run("post succeeds after recovery probe misses", func(t *testing.T) {
		store := &p2IngestionStore{}
		completed := 0
		store.scopedComplete = func(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
			completed++
			return nil
		}
		// Default p2UseCases.GetEntry returns ErrNotFound, so the first probe misses;
		// default CreateDraft plus overridden Post produce the posted result.
		uc := &p2UseCases{postFn: func(context.Context, publicapplication.PostEntryCommand) (publicapplication.EntryResult, error) {
			return publicapplication.EntryResult{Entry: posted}, nil
		}}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(types.NewJournalEntryID())
		got, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if err != nil || got.ID != postedID || completed != 1 {
			t.Fatalf("post recovery = %+v %v; completes=%d", got, err, completed)
		}
	})

	t.Run("post fails but second recovery probe succeeds", func(t *testing.T) {
		postErr := errors.New("post failed")
		probes := 0
		uc := &p2UseCases{
			postFn: func(context.Context, publicapplication.PostEntryCommand) (publicapplication.EntryResult, error) {
				return publicapplication.EntryResult{}, postErr
			},
			getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
				probes++
				if probes == 1 {
					return journal.JournalEntry{}, publicapplication.NewError(publicapplication.ErrNotFound, "missing", nil)
				}
				return posted, nil
			},
		}
		store := &p2IngestionStore{}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(postedID)
		got, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if err != nil || got.ID != postedID || probes != 2 {
			t.Fatalf("second recovery = %+v %v; probes=%d", got, err, probes)
		}
	})

	t.Run("complete error after second recovery succeeds", func(t *testing.T) {
		postErr := errors.New("post failed")
		sentinel := errors.New("complete committed record failed")
		probes := 0
		uc := &p2UseCases{
			postFn: func(context.Context, publicapplication.PostEntryCommand) (publicapplication.EntryResult, error) {
				return publicapplication.EntryResult{}, postErr
			},
			getFn: func(context.Context, publicapplication.GetEntryQuery) (journal.JournalEntry, error) {
				probes++
				if probes == 1 {
					return journal.JournalEntry{}, publicapplication.NewError(publicapplication.ErrNotFound, "missing", nil)
				}
				return posted, nil
			},
		}
		store := &p2IngestionStore{scopedComplete: func(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
			return sentinel
		}}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(postedID)
		_, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if !errors.Is(err, sentinel) || probes != 2 {
			t.Fatalf("second recovery complete error = %v; probes=%d", err, probes)
		}
	})

	t.Run("post fails and both recovery probes miss", func(t *testing.T) {
		postErr := errors.New("post failed")
		uc := &p2UseCases{
			postFn: func(context.Context, publicapplication.PostEntryCommand) (publicapplication.EntryResult, error) {
				return publicapplication.EntryResult{}, postErr
			},
			// getFn nil => default ErrNotFound for both probes.
		}
		store := &p2IngestionStore{}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(types.NewJournalEntryID())
		_, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if !errors.Is(err, ErrIdempotencyInProgress) || !errors.Is(err, postErr) {
			t.Fatalf("in-progress error = %v", err)
		}
	})

	t.Run("complete error after successful post", func(t *testing.T) {
		sentinel := errors.New("complete after post failed")
		store := &p2IngestionStore{scopedComplete: func(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
			return sentinel
		}}
		uc := &p2UseCases{postFn: func(context.Context, publicapplication.PostEntryCommand) (publicapplication.EntryResult, error) {
			return publicapplication.EntryResult{Entry: posted}, nil
		}}
		svc := &defaultEventService{idempotencyStore: store, useCases: uc}
		existing := started
		existing.EntryID = uuid.UUID(types.NewJournalEntryID())
		_, err := svc.recoverStartedIngestion(
			ctx, store, companyUUID, "event", "key", hash, existing, entry, requestContext)
		if !errors.Is(err, sentinel) {
			t.Fatalf("post-complete error = %v", err)
		}
	})
}
