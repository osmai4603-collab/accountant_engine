package sdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	"github.com/osmai4603-collab/accountant_engine/internal/orbitals/subledgers"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

type kernelWriteOffRepo struct {
	subledgers.ReceivableRepository
	line     subledgers.OpenLine
	getCalls int
}

func (repo *kernelWriteOffRepo) GetOpenLine(_ context.Context, companyID, lineID uuid.UUID) (subledgers.OpenLine, error) {
	repo.getCalls++
	if repo.line.ID != lineID || repo.line.CompanyID != companyID {
		return subledgers.OpenLine{}, subledgers.ErrNotFound
	}
	return repo.line, nil
}

func TestWriteOffAtomicUsesKernelMutationAndReplaysBeforeReadingLine(t *testing.T) {
	ctx := context.Background()
	adapter, ports, fixtureEntry, companyID := observerTestFixture(t)
	defer adapter.Close()
	service, err := sdk.NewApplicationService(ports)
	if err != nil {
		t.Fatalf("new application service: %v", err)
	}
	poster, ok := service.(subledgers.WriteOffPostingService)
	if !ok {
		t.Fatal("SDK application service does not expose the kernel write-off capability")
	}
	amount, err := financialtypes.NewMoneyFromString("100", "USD")
	if err != nil {
		t.Fatal(err)
	}
	writeOffAmount, err := financialtypes.NewMoneyFromString("40", "USD")
	if err != nil {
		t.Fatal(err)
	}
	line := subledgers.OpenLine{
		ID: uuid.New(), CompanyID: uuid.UUID(companyID), ControlAccountID: uuid.UUID(fixtureEntry.Lines[0].AccountID),
		JournalEntryID: uuid.UUID(fixtureEntry.ID), Kind: subledgers.LineReceivable,
		OriginalAmount: amount, ResidualAmount: amount,
		FunctionalOriginalAmount: amount, FunctionalResidualAmount: amount,
		PostingDate: fixtureEntry.EffectiveDate, DocumentDate: fixtureEntry.EffectiveDate,
	}
	lineData, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	companyCtx := storage.WithCompanyContext(ctx, companyID)
	if err := adapter.Driver().PutOpenLineJSON(companyCtx, financialtypes.CompanyID(companyID), line.ID, lineData); err != nil {
		t.Fatalf("seed memory open line: %v", err)
	}
	repo := &kernelWriteOffRepo{line: line}
	ledger := subledgers.NewReceivableLedgerForCompany(repo, uuid.UUID(companyID))
	params := subledgers.WriteOffParams{
		JournalID:           uuid.UUID(fixtureEntry.JournalID),
		AdjustmentAccountID: uuid.UUID(fixtureEntry.Lines[1].AccountID),
		IdempotencyKey:      "writeoff-kernel-r2",
		Date:                time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
		Description:         "bad debt write-off",
	}
	fault := errors.New("response lost after commit")
	unknownOutcomeCtx := storage.WithFaultInjector(companyCtx, func(point storage.FaultPoint) error {
		if point == storage.FaultAfterCommit {
			return fault
		}
		return nil
	})
	if _, err := ledger.WriteOffAtomic(unknownOutcomeCtx, poster, line.ID, writeOffAmount, params, "poster"); !errors.Is(err, fault) {
		t.Fatalf("first write-off outcome = %v", err)
	}
	if repo.getCalls != 1 {
		t.Fatalf("open line reads after first attempt = %d, want 1", repo.getCalls)
	}
	updatedJSON, err := adapter.Driver().GetOpenLineJSON(companyCtx, financialtypes.CompanyID(companyID), line.ID)
	if err != nil {
		t.Fatal(err)
	}
	var updated subledgers.OpenLine
	if err := json.Unmarshal(updatedJSON, &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.ResidualAmount.Equal(mustMoney(t, "60", "USD")) || !updated.WrittenOffAmount.Equal(writeOffAmount) {
		t.Fatalf("atomic line mutation = %+v", updated)
	}

	replayed, err := ledger.WriteOffAtomic(companyCtx, poster, line.ID, writeOffAmount, params, "poster")
	if err != nil || replayed.Status != "posted" || replayed.SequenceNumber != 1 {
		t.Fatalf("retry replay = %+v, %v", replayed, err)
	}
	if repo.getCalls != 1 {
		t.Fatalf("retry read mutable open line %d times, want no additional read", repo.getCalls)
	}
	stored, err := ports.Entries.GetEntry(companyCtx, companyID, types.JournalEntryID(replayed.ID))
	if err != nil || stored.Status != "posted" {
		t.Fatalf("persisted replay entry = %+v, %v", stored, err)
	}

	conflictingParams := params
	conflictingAmount, err := financialtypes.NewMoneyFromString("41", "USD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.WriteOffAtomic(companyCtx, poster, line.ID, conflictingAmount, conflictingParams, "poster"); !errors.Is(err, storage.ErrIdempotencyPayloadConflict) {
		t.Fatalf("same key with different amount = %v", err)
	}
	if repo.getCalls != 1 {
		t.Fatalf("conflicting replay read mutable open line %d times", repo.getCalls)
	}
}

func mustMoney(t *testing.T, amount, currency string) financialtypes.Money {
	t.Helper()
	value, err := financialtypes.NewMoneyFromString(amount, currency)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
