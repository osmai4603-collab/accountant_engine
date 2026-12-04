package sdk

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicevents "github.com/osmai4603-collab/accountant_engine/pkg/spi/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

type statusIdempotencyStore struct {
	record publicevents.Ingestion
	found  bool
	err    error
}

func (s *statusIdempotencyStore) GetPublicEventIngestion(context.Context, uuid.UUID, string) (publicevents.Ingestion, bool, error) {
	return s.record, s.found, s.err
}

func (s *statusIdempotencyStore) ClaimPublicEventIngestion(context.Context, publicevents.Ingestion) (publicevents.Ingestion, bool, error) {
	return publicevents.Ingestion{}, false, nil
}

func (s *statusIdempotencyStore) CompletePublicEventIngestion(context.Context, uuid.UUID, string, journal.JournalEntry) error {
	return nil
}

func (s *statusIdempotencyStore) FailPublicEventIngestion(context.Context, uuid.UUID, string, string) error {
	return nil
}

type scopedStatusIdempotencyStore struct {
	statusIdempotencyStore
}

func (s *scopedStatusIdempotencyStore) GetPublicEventIngestionForSource(context.Context, uuid.UUID, string, string) (publicevents.Ingestion, bool, error) {
	return s.record, s.found, s.err
}

func (s *scopedStatusIdempotencyStore) CompletePublicEventIngestionForSource(context.Context, uuid.UUID, string, string, string, journal.JournalEntry) error {
	return nil
}

func (s *scopedStatusIdempotencyStore) FailPublicEventIngestionForSource(context.Context, uuid.UUID, string, string, string, string) error {
	return nil
}

func TestGetEventStatusProjectsIngestionRecord(t *testing.T) {
	companyID := types.NewCompanyID()
	entryID := types.NewJournalEntryID()
	store := &scopedStatusIdempotencyStore{statusIdempotencyStore: statusIdempotencyStore{
		record: publicevents.Ingestion{
			CompanyID:          uuid.UUID(companyID),
			IdempotencyKey:     "event-key",
			SourceSystem:       "erp",
			EventType:          "invoice.created",
			PayloadHash:        "hash",
			PayloadHashVersion: PublicEventPayloadHashVersion,
			EntryID:            uuid.UUID(entryID),
			Status:             publicevents.StatusCompleted,
		},
		found: true,
	}}
	service := &defaultEventService{idempotencyStore: store}

	status, err := service.GetEventStatus(context.Background(), EventStatusQuery{
		CompanyID: companyID, SourceSystem: "erp", IdempotencyKey: " event-key ",
	})
	if err != nil {
		t.Fatalf("GetEventStatus: %v", err)
	}
	if status.CompanyID != companyID || status.SourceSystem != "erp" || status.IdempotencyKey != "event-key" {
		t.Fatalf("status identity = %#v", status)
	}
	if status.EventType != "invoice.created" || status.Status != publicevents.StatusCompleted {
		t.Fatalf("status state = %#v", status)
	}
	if status.EntryID != entryID || status.PayloadHash != "hash" || status.PayloadHashVersion != PublicEventPayloadHashVersion {
		t.Fatalf("status result = %#v", status)
	}
}

func TestGetEventStatusErrorsAreClassified(t *testing.T) {
	companyID := types.NewCompanyID()
	ctx := context.Background()

	t.Run("missing store", func(t *testing.T) {
		service := &defaultEventService{}
		_, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID, IdempotencyKey: "key"})
		if !errors.Is(err, ErrIdempotencyStateUnavailable) || !errors.Is(err, publicapplication.ErrDependencyUnavailable) {
			t.Fatalf("error = %v, want idempotency state unavailable", err)
		}
	})

	t.Run("record not found", func(t *testing.T) {
		service := &defaultEventService{idempotencyStore: &statusIdempotencyStore{}}
		_, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID, IdempotencyKey: "key"})
		if !errors.Is(err, ErrIdempotencyRecordNotFound) || !errors.Is(err, publicapplication.ErrNotFound) {
			t.Fatalf("error = %v, want idempotency record not found", err)
		}
	})

	t.Run("source scoping unavailable", func(t *testing.T) {
		service := &defaultEventService{idempotencyStore: &statusIdempotencyStore{found: true}}
		_, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID, SourceSystem: "erp", IdempotencyKey: "key"})
		if !errors.Is(err, ErrIdempotencyStateUnavailable) || !errors.Is(err, publicapplication.ErrDependencyUnavailable) {
			t.Fatalf("error = %v, want idempotency state unavailable", err)
		}
	})

	t.Run("validation", func(t *testing.T) {
		service := &defaultEventService{idempotencyStore: &statusIdempotencyStore{found: true}}
		if _, err := service.GetEventStatus(ctx, EventStatusQuery{IdempotencyKey: "key"}); !errors.Is(err, publicapplication.ErrValidation) {
			t.Fatalf("missing company error = %v, want validation", err)
		}
		if _, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID}); !errors.Is(err, publicapplication.ErrValidation) {
			t.Fatalf("missing key error = %v, want validation", err)
		}
	})

	t.Run("ledger conflict", func(t *testing.T) {
		service := &defaultEventService{idempotencyStore: &statusIdempotencyStore{found: true}}
		ctx := storage.WithLedgerContext(context.Background(), "primary")
		_, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID, IdempotencyKey: "key", LedgerID: "IFRS"})
		if !errors.Is(err, storage.ErrScopeViolation) {
			t.Fatalf("error = %v, want ledger scope violation", err)
		}
	})

	t.Run("store failure", func(t *testing.T) {
		storeErr := errors.New("store unavailable")
		service := &defaultEventService{idempotencyStore: &statusIdempotencyStore{err: storeErr}}
		_, err := service.GetEventStatus(ctx, EventStatusQuery{CompanyID: companyID, IdempotencyKey: "key"})
		if !errors.Is(err, storeErr) {
			t.Fatalf("error = %v, want store failure", err)
		}
	})
}
