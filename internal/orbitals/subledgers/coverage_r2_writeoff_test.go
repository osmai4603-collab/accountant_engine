package subledgers

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	posting "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
)

type r2WriteOffRepo struct {
	line     OpenLine
	lineErr  error
	entry    posting.JournalEntry
	entryErr error
	confirm  error
}

func (r *r2WriteOffRepo) GetOpenLine(context.Context, uuid.UUID, uuid.UUID) (OpenLine, error) {
	if r.lineErr != nil {
		return OpenLine{}, r.lineErr
	}
	return r.line, nil
}
func (r *r2WriteOffRepo) GetEntryByIDForCompany(context.Context, uuid.UUID, uuid.UUID) (posting.JournalEntry, error) {
	if r.entryErr != nil {
		return posting.JournalEntry{}, r.entryErr
	}
	return r.entry, nil
}
func (r *r2WriteOffRepo) CompareAndSaveOpenLinesAndDraft(context.Context, []OpenLine, []OpenLine, posting.JournalEntry) error {
	return nil
}
func (r *r2WriteOffRepo) SaveOpenLine(context.Context, OpenLine) error { return nil }
func (r *r2WriteOffRepo) ListOpenLines(context.Context, string) ([]OpenLine, error) {
	return nil, nil
}
func (r *r2WriteOffRepo) ListOpenLinesForCompany(context.Context, uuid.UUID, string) ([]OpenLine, error) {
	return nil, nil
}
func (r *r2WriteOffRepo) ListOpenLinesForCompanyContext(context.Context, uuid.UUID, string) ([]OpenLine, error) {
	return nil, nil
}
func (r *r2WriteOffRepo) ConfirmOpenLineWriteOff(context.Context, OpenLine, OpenLine, posting.JournalEntry) error {
	return r.confirm
}

func TestCovR2PayableConfirmWriteOffAndBranches(t *testing.T) {
	ctx := context.Background()
	companyID, controlID := uuid.New(), uuid.New()
	repo := NewMemoryRepository()
	ledger := NewPayableLedgerForCompany(repo, companyID)
	params := covWriteOffParams()

	line := covWriteOffLine(t, companyID, controlID, LinePayable)
	if err := repo.SaveOpenLine(ctx, line); err != nil {
		t.Fatal(err)
	}
	draft, err := ledger.PrepareWriteOff(line.ID, covMoney(t, "20", "USD"), params)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	repo.mu.Lock()
	posted := draft
	posted.Status = posting.EntryPosted
	repo.drafts[posted.ID] = posted
	repo.mu.Unlock()
	if err := ledger.ConfirmWriteOff(line.ID, posted.ID); err != nil {
		t.Fatalf("payable confirm: %v", err)
	}
	confirmed, err := repo.GetOpenLine(ctx, companyID, line.ID)
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.PendingWriteOffID != uuid.Nil || !confirmed.ResidualAmount.Equal(covMoney(t, "80", "USD")) ||
		!confirmed.WrittenOffAmount.Equal(covMoney(t, "20", "USD")) || confirmed.Closed {
		t.Fatalf("unexpected confirmed line: %+v", confirmed)
	}
	if err := ledger.ConfirmWriteOff(line.ID, posted.ID); !errors.Is(err, ErrNoPendingWriteOff) {
		t.Fatalf("second confirm error = %v", err)
	}
	if err := ledger.ConfirmWriteOff(uuid.New(), posted.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing line error = %v", err)
	}

	// company scope mismatch surfaces as not found because GetOpenLine is company-scoped.
	other := NewPayableLedgerForCompany(repo, uuid.New())
	line2 := covWriteOffLine(t, companyID, controlID, LinePayable)
	if err := repo.SaveOpenLine(ctx, line2); err != nil {
		t.Fatal(err)
	}
	draft2, err := ledger.PrepareWriteOff(line2.ID, covMoney(t, "10", "USD"), params)
	if err != nil {
		t.Fatal(err)
	}
	repo.mu.Lock()
	p2 := draft2
	p2.Status = posting.EntryPosted
	repo.drafts[p2.ID] = p2
	repo.mu.Unlock()
	if err := other.ConfirmWriteOff(line2.ID, p2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("scoped mismatch error = %v", err)
	}
}

func TestCovR2ConfirmWriteOffRepoErrorBranches(t *testing.T) {
	companyID, controlID := uuid.New(), uuid.New()
	base := NewMemoryRepository()
	line := covWriteOffLine(t, companyID, controlID, LineReceivable)
	line.PendingWriteOffID = uuid.New()
	line.PendingWriteOffAmount = covMoney(t, "15", "USD")
	line.WriteOffAdjustmentAccountID = uuid.New()
	if err := base.SaveOpenLine(context.Background(), line); err != nil {
		t.Fatal(err)
	}
	entry := posting.JournalEntry{
		ID: line.PendingWriteOffID, CompanyID: companyID, Status: posting.EntryPosted,
		DocumentReference: writeOffReference(line.ID, line.PendingWriteOffID),
		EntryDate:         covDate(2), Date: covDate(2),
	}
	repo := &r2WriteOffRepo{line: line, entry: entry}
	if err := confirmOpenLineWriteOff(repo, companyID, line.ID, line.PendingWriteOffID); err != nil {
		t.Fatalf("confirm with custom repo: %v", err)
	}

	repo.entryErr = errors.New("get entry failed")
	if err := confirmOpenLineWriteOff(repo, companyID, line.ID, line.PendingWriteOffID); err == nil || err.Error() != "get entry failed" {
		t.Fatalf("expected get entry error, got %v", err)
	}
	repo.entryErr = nil
	repo.entry.Status = posting.EntryDraft
	if err := confirmOpenLineWriteOff(repo, companyID, line.ID, line.PendingWriteOffID); !errors.Is(err, posting.ErrEntryNotPosted) {
		t.Fatalf("non-posted error = %v", err)
	}
	repo.entry.Status = posting.EntryPosted
	repo.lineErr = errors.New("get line failed")
	if err := confirmOpenLineWriteOff(repo, companyID, line.ID, line.PendingWriteOffID); err == nil || err.Error() != "get line failed" {
		t.Fatalf("expected get line error, got %v", err)
	}
	repo.lineErr = nil
	repo.line.CompanyID = uuid.New()
	if err := confirmOpenLineWriteOff(repo, companyID, line.ID, line.PendingWriteOffID); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("company mismatch error = %v", err)
	}
}
