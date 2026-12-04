package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

type txObservation struct {
	opName   string
	duration time.Duration
	err      error
}

type txObserver struct {
	mu           sync.Mutex
	observations []txObservation
}

func (o *txObserver) ObservePosting(context.Context, string, time.Duration, error)  {}
func (o *txObserver) ObserveReversal(context.Context, string, time.Duration, error) {}
func (o *txObserver) ObserveStorageTx(_ context.Context, opName string, duration time.Duration, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.observations = append(o.observations, txObservation{opName: opName, duration: duration, err: err})
}

func (o *txObserver) snapshot() []txObservation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]txObservation(nil), o.observations...)
}

func TestDriverObserverReportsTransactionOutcomes(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for observer test: %v", err)
	}
	observer := &txObserver{}
	driver.SetObserver(observer)
	if driver.Observer() != publicapplication.Observer(observer) {
		t.Fatal("SetObserver did not install the observer")
	}

	companyCtx := storage.WithCompanyContext(ctx, types.NewCompanyID())
	if err := driver.Execute(companyCtx, func(context.Context, storage.UnitOfWork) error {
		return nil
	}); err != nil {
		t.Fatalf("successful transaction: %v", err)
	}
	rejected := errors.New("reject transaction")
	if err := driver.Execute(companyCtx, func(context.Context, storage.UnitOfWork) error {
		return rejected
	}); !errors.Is(err, rejected) {
		t.Fatalf("failed transaction error = %v, want %v", err, rejected)
	}

	observations := observer.snapshot()
	if len(observations) != 2 {
		t.Fatalf("observations = %d, want 2: %+v", len(observations), observations)
	}
	for i, observation := range observations {
		if observation.opName != "postgres.unit_of_work" {
			t.Fatalf("observation %d opName = %q", i, observation.opName)
		}
		if observation.duration <= 0 {
			t.Fatalf("observation %d duration = %v", i, observation.duration)
		}
	}
	if observations[0].err != nil {
		t.Fatalf("successful transaction reported error: %v", observations[0].err)
	}
	if !errors.Is(observations[1].err, rejected) {
		t.Fatalf("failed transaction error = %v, want %v", observations[1].err, rejected)
	}

	driver.SetObserver(nil)
	if _, ok := driver.Observer().(publicapplication.NoopObserver); !ok {
		t.Fatalf("nil observer did not restore no-op, got %T", driver.Observer())
	}
}

// Direct Driver ports use WithCompanyTx rather than ExecuteWithOptions. An
// unscoped call is its own transaction boundary and must be reported with the
// distinct company-tx operation name, including the callback error.
func TestDriverObserverReportsUnscopedCompanyTransactions(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for company transaction observer test: %v", err)
	}
	defer driver.Close()

	f := phase8ProvisionCompany(t, ctx, driver, "R3OBS")
	observer := &txObserver{}
	driver.SetObserver(observer)

	if _, err := driver.NextSequence(ctx, f.companyID, f.journalID); err != nil {
		t.Fatalf("unscoped NextSequence: %v", err)
	}
	completionErr := driver.Complete(ctx, f.companyID, "r3-observer-missing", "", types.NewJournalEntryID(), nil)
	if completionErr == nil {
		t.Fatal("expected direct Complete on a missing record to fail")
	}

	observations := observer.snapshot()
	if len(observations) != 2 {
		t.Fatalf("observations = %d, want 2: %+v", len(observations), observations)
	}
	for i, observation := range observations {
		if observation.opName != "postgres.company_tx" {
			t.Fatalf("observation %d opName = %q, want postgres.company_tx", i, observation.opName)
		}
		if observation.duration <= 0 {
			t.Fatalf("observation %d duration = %v", i, observation.duration)
		}
	}
	if observations[0].err != nil {
		t.Fatalf("successful company transaction reported error: %v", observations[0].err)
	}
	if !errors.Is(observations[1].err, completionErr) {
		t.Fatalf("failed company transaction error = %v, want %v", observations[1].err, completionErr)
	}
}

// A Driver port called from inside Execute joins the outer unit of work. The
// outer transaction reports one unit-of-work observation and the joined call
// must not add a second company-tx observation.
func TestDriverObserverDoesNotDoubleReportJoinedCompanyTransactions(t *testing.T) {
	ctx := context.Background()
	driver, err := newIsolatedPostgresDriver(t, ctx)
	if err != nil {
		t.Skipf("PostgreSQL not available for joined company transaction observer test: %v", err)
	}
	defer driver.Close()

	f := phase8ProvisionCompany(t, ctx, driver, "R3JOIN")
	observer := &txObserver{}
	driver.SetObserver(observer)

	companyCtx := storage.WithCompanyContext(ctx, f.companyID)
	if err := driver.Execute(companyCtx, func(txCtx context.Context, _ storage.UnitOfWork) error {
		_, err := driver.NextSequence(txCtx, f.companyID, f.journalID)
		return err
	}); err != nil {
		t.Fatalf("outer unit of work: %v", err)
	}

	observations := observer.snapshot()
	if len(observations) != 1 {
		t.Fatalf("observations = %d, want 1: %+v", len(observations), observations)
	}
	if observations[0].opName != "postgres.unit_of_work" {
		t.Fatalf("joined observation opName = %q, want postgres.unit_of_work", observations[0].opName)
	}
	if observations[0].err != nil {
		t.Fatalf("joined observation reported error: %v", observations[0].err)
	}
}
