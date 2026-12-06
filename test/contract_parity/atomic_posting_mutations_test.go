package contract_parity

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
	"github.com/shopspring/decimal"
)

func TestContractParity_AtomicPostingMutationRollbackAndReplay(t *testing.T) {
	ForEachStorageAdapter(t, "AtomicPostingMutationRollbackAndReplay", func(t *testing.T, h *StorageAdapterHarness, f UnifiedFixture) {
		writer, ok := h.Ports.Posting.(storage.AtomicPostingMutationWriter)
		if !ok {
			t.Fatal("posting adapter does not implement AtomicPostingMutationWriter")
		}
		ctx := storage.WithCompanyContext(context.Background(), f.Company.ID)

		newMutation := func(id uuid.UUID) storage.PostingMutation {
			partnerID, controlID := uuid.New(), types.NewAccountID()
			return storage.PostingMutation{
				Kind: storage.PostingMutationOpenLineCreate, CompanyID: f.Company.ID, RecordID: id,
				ControlAccountID: controlID, PartnerID: (*types.PartnerID)(&partnerID),
				UpdatedData: []byte(fmt.Sprintf(`{"ID":%q,"CompanyID":%q,"PartnerID":%q,"ControlAccountID":%q,"Kind":"receivable"}`,
					id.String(), f.Company.ID.String(), partnerID.String(), controlID.String())),
			}
		}
		newCommit := func(id types.JournalEntryID, key string) storage.PostingCommit {
			at := time.Date(2026, time.January, 15, 0, 0, 0, 0, time.UTC)
			zero := mustMoney("0", f.FunctionalCurrency)
			amount := mustMoney("10", f.FunctionalCurrency)
			return storage.PostingCommit{
				Entry: journal.JournalEntry{
					ID: id, CompanyID: f.Company.ID, JournalID: f.Journal.ID, FiscalPeriodID: f.OpenPeriod.ID,
					EntryNumber: "", Description: "Atomic mutation contract", EffectiveDate: at, PostingDate: at,
					Status: journal.EntryDraft, Classification: journal.EntryClassRegular,
					TransactionCurrency: f.FunctionalCurrency, ExchangeRate: decimal.NewFromInt(1),
					Lines: []journal.EntryLine{
						{ID: types.NewJournalEntryLineID(), AccountID: f.CashAccount.ID, TransactionAmount: amount,
							TransactionCurrency: f.FunctionalCurrency, ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: amount, FunctionalCredit: zero},
						{ID: types.NewJournalEntryLineID(), AccountID: f.RevenueAccount.ID, TransactionAmount: amount,
							TransactionCurrency: f.FunctionalCurrency, ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: zero, FunctionalCredit: amount},
					},
				},
				Operation: storage.OperationPost, ActorID: "contract-parity", Reason: "atomic mutation contract",
				Idempotency: &storage.PostingIdempotency{
					Key: key, Scope: fmt.Sprintf("company=%s|operation=post|key=%s", f.Company.ID, key), PayloadHash: "hash-" + key,
				},
			}
		}
		assertLineExists := func(id uuid.UUID, want bool) {
			t.Helper()
			got, err := h.OpenLineExists(ctx, f.Company.ID, id)
			if err != nil || got != want {
				t.Fatalf("open line %s exists=%t, want %t (err=%v)", id, got, want, err)
			}
		}
		assertEntryMissing := func(id types.JournalEntryID) {
			t.Helper()
			if _, err := h.Ports.Entries.GetEntry(ctx, f.Company.ID, id); !errors.Is(err, storage.ErrEntryNotFound) {
				t.Fatalf("entry survived rollback: %v", err)
			}
		}

		rollbackEntryID, rollbackLineID := types.NewJournalEntryID(), uuid.New()
		rollbackCommit, rollbackMutation := newCommit(rollbackEntryID, "contract-rollback"), newMutation(rollbackLineID)
		fault := errors.New("fault before audit")
		faultCtx := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
			if point == storage.FaultBeforeAudit {
				return fault
			}
			return nil
		})
		if _, err := writer.CommitPostingWithMutations(faultCtx, rollbackCommit, []storage.PostingMutation{rollbackMutation}); !errors.Is(err, fault) {
			t.Fatalf("rollback fault = %v", err)
		}
		assertEntryMissing(rollbackEntryID)
		assertLineExists(rollbackLineID, false)
		posted, err := writer.CommitPostingWithMutations(ctx, rollbackCommit, []storage.PostingMutation{rollbackMutation})
		if err != nil || posted.SequenceNumber != 1 {
			t.Fatalf("posting after rollback = sequence %d, err=%v; want sequence 1", posted.SequenceNumber, err)
		}
		assertLineExists(rollbackLineID, true)

		unknownEntryID, unknownLineID := types.NewJournalEntryID(), uuid.New()
		unknownCommit, unknownMutation := newCommit(unknownEntryID, "contract-unknown-outcome"), newMutation(unknownLineID)
		lostResponse := errors.New("response lost after commit")
		unknownCtx := storage.WithFaultInjector(ctx, func(point storage.FaultPoint) error {
			if point == storage.FaultAfterCommit {
				return lostResponse
			}
			return nil
		})
		if _, err := writer.CommitPostingWithMutations(unknownCtx, unknownCommit, []storage.PostingMutation{unknownMutation}); !errors.Is(err, lostResponse) {
			t.Fatalf("unknown outcome = %v", err)
		}
		assertLineExists(unknownLineID, true)
		replayed, err := writer.CommitPostingWithMutations(ctx, unknownCommit, []storage.PostingMutation{unknownMutation})
		if err != nil || replayed.ID != unknownEntryID || replayed.SequenceNumber != 2 {
			t.Fatalf("unknown outcome replay = id %s sequence %d, err=%v", replayed.ID, replayed.SequenceNumber, err)
		}
		assertLineExists(unknownLineID, true)

		concurrentEntryID, concurrentLineID := types.NewJournalEntryID(), uuid.New()
		concurrentCommit, concurrentMutation := newCommit(concurrentEntryID, "contract-concurrent-replay"), newMutation(concurrentLineID)
		start := make(chan struct{})
		results := make(chan journal.JournalEntry, 2)
		errs := make(chan error, 2)
		var workers sync.WaitGroup
		for range 2 {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				entry, err := writer.CommitPostingWithMutations(ctx, concurrentCommit, []storage.PostingMutation{concurrentMutation})
				results <- entry
				errs <- err
			}()
		}
		close(start)
		workers.Wait()
		close(results)
		close(errs)
		var concurrentSequence int64
		for err := range errs {
			if err != nil {
				t.Fatalf("concurrent idempotent post: %v", err)
			}
		}
		for entry := range results {
			if entry.ID != concurrentEntryID {
				t.Fatalf("concurrent replay entry id = %s, want %s", entry.ID, concurrentEntryID)
			}
			if concurrentSequence == 0 {
				concurrentSequence = entry.SequenceNumber
			} else if entry.SequenceNumber != concurrentSequence {
				t.Fatalf("concurrent replay sequences = %d and %d", concurrentSequence, entry.SequenceNumber)
			}
		}
		assertLineExists(concurrentLineID, true)
	})
}
