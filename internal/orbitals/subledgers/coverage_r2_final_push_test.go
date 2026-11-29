package subledgers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	financialtypes "github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
	posting "github.com/osmai4603-collab/accounting_engine/internal/orbitals/postingcompat"
	apitypes "github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

type r2NoReaderRepo struct{ *MemoryRepository }

type r2EntryReaderRepo struct {
	*MemoryRepository
	entry posting.JournalEntry
	err   error
}

func (r *r2EntryReaderRepo) GetEntryByIDForCompany(context.Context, uuid.UUID, uuid.UUID) (posting.JournalEntry, error) {
	if r.err != nil {
		return posting.JournalEntry{}, r.err
	}
	return r.entry, nil
}

type r2ParityRepo struct {
	lines                      []OpenLine
	assets                     []FixedAsset
	items                      []BankItem
	lineErr, assetErr, itemErr error
}

func (r *r2ParityRepo) ListOpenLinesForCompanyContext(context.Context, uuid.UUID, string) ([]OpenLine, error) {
	if r.lineErr != nil {
		return nil, r.lineErr
	}
	return r.lines, nil
}
func (r *r2ParityRepo) ListFixedAssetsForCompanyContext(context.Context, uuid.UUID) ([]FixedAsset, error) {
	if r.assetErr != nil {
		return nil, r.assetErr
	}
	return r.assets, nil
}
func (r *r2ParityRepo) ListBankItemsForCompany(context.Context, uuid.UUID, string) ([]BankItem, error) {
	if r.itemErr != nil {
		return nil, r.itemErr
	}
	return r.items, nil
}

func TestR2FinalFixedAssetBranches(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	asOf := covDate(5)

	// CapitalizeCWIPContext branches
	repo := NewMemoryRepository()
	ledger := NewFixedAssetLedgerForCompany(repo, nil, companyID)
	if _, err := ledger.CapitalizeCWIPContext(ctx, uuid.New(), uuid.Nil, asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	if _, err := ledger.CapitalizeCWIPContext(ctx, uuid.New(), uuid.New(), time.Time{}); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	missing := r2Asset(companyID)
	if _, err := ledger.CapitalizeCWIPContext(ctx, missing.ID, uuid.New(), asOf); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
	notCWIP := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, notCWIP); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.CapitalizeCWIPContext(ctx, notCWIP.ID, uuid.New(), asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}

	// ConfirmCWIPCapitalizationContext branches
	cwip := r2Asset(companyID)
	cwip.IsCWIP = true
	cwip.CurrentBookValue = covMoneyRaw("10", "USD")
	if err := repo.SaveFixedAsset(ctx, cwip); err != nil {
		t.Fatal(err)
	}
	draft, err := ledger.CapitalizeCWIPContext(ctx, cwip.ID, uuid.New(), asOf)
	if err != nil {
		t.Fatal(err)
	}
	// reader not implemented
	noReader := NewFixedAssetLedgerForCompany(r2NoReaderRepo{MemoryRepository: NewMemoryRepository()}, nil, companyID)
	cwipNR := cwip
	cwipNR.PendingOperation = FixedAssetOperationCWIPCapitalization
	cwipNR.PendingOperationEntryID = draft.ID
	if err := noReader.repo.SaveFixedAsset(ctx, cwipNR); err != nil {
		t.Fatal(err)
	}
	if err := noReader.ConfirmCWIPCapitalizationContext(ctx, cwipNR.ID, draft.ID); !errors.Is(err, posting.ErrEntryNotFound) {
		t.Fatalf("err=%v", err)
	}

	// reader returns error
	errRepo := &r2EntryReaderRepo{MemoryRepository: NewMemoryRepository(), err: errors.New("boom")}
	errLedger := NewFixedAssetLedgerForCompany(errRepo, nil, companyID)
	cwipE := cwipNR
	if err := errRepo.SaveFixedAsset(ctx, cwipE); err != nil {
		t.Fatal(err)
	}
	if err := errLedger.ConfirmCWIPCapitalizationContext(ctx, cwipE.ID, draft.ID); err == nil || err.Error() != "boom" {
		t.Fatalf("err=%v", err)
	}

	// entry not posted / mismatch
	mmRepo := &r2EntryReaderRepo{MemoryRepository: NewMemoryRepository(), entry: posting.JournalEntry{ID: draft.ID, CompanyID: companyID, Status: posting.EntryDraft, DocumentReference: draft.DocumentReference}}
	mmLedger := NewFixedAssetLedgerForCompany(mmRepo, nil, companyID)
	cwipM := cwipNR
	if err := mmRepo.SaveFixedAsset(ctx, cwipM); err != nil {
		t.Fatal(err)
	}
	if err := mmLedger.ConfirmCWIPCapitalizationContext(ctx, cwipM.ID, draft.ID); !errors.Is(err, posting.ErrEntryNotPosted) {
		t.Fatalf("err=%v", err)
	}

	// get asset error / invalid op
	if err := ledger.ConfirmCWIPCapitalizationContext(ctx, uuid.New(), draft.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
	if err := ledger.ConfirmCWIPCapitalizationContext(ctx, cwip.ID, uuid.New()); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}

	// ConfirmDepreciationContext branches
	dRepo := NewMemoryRepository()
	dLedger := NewFixedAssetLedgerForCompany(dRepo, nil, companyID)
	dAsset := r2Asset(companyID)
	dAsset.InServiceDate = covDate(1)
	if err := dRepo.SaveFixedAsset(ctx, dAsset); err != nil {
		t.Fatal(err)
	}
	draftDep, amt, err := dLedger.MonthlyDepreciationContext(ctx, dAsset.ID, uuid.New(), asOf)
	if err != nil {
		t.Fatal(err)
	}
	// disposed
	disp := r2Asset(companyID)
	dt := covDate(1)
	disp.DisposedAt = &dt
	if err := dRepo.SaveFixedAsset(ctx, disp); err != nil {
		t.Fatal(err)
	}
	if err := dLedger.ConfirmDepreciationContext(ctx, disp.ID, draftDep.ID, amt, asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	// amount mismatch
	if err := dLedger.ConfirmDepreciationContext(ctx, dAsset.ID, draftDep.ID, covMoneyRaw("1", "USD"), asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	// success path
	dRepo.mu.Lock()
	dp := draftDep
	dp.Status = posting.EntryPosted
	dRepo.drafts[dp.ID] = dp
	dRepo.mu.Unlock()
	if err := dLedger.ConfirmDepreciationContext(ctx, dAsset.ID, dp.ID, amt, asOf); err != nil {
		t.Fatalf("err=%v", err)
	}
	// already exists same month
	if err := dLedger.ConfirmDepreciationContext(ctx, dAsset.ID, dp.ID, amt, asOf); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("err=%v", err)
	}

	// depreciationUpdate valid branch already covered above; clamp branch is data-dependent - skip forcing unreachable.

	// ImpairAssetContext branches
	iRepo := NewMemoryRepository()
	iLedger := NewFixedAssetLedgerForCompany(iRepo, nil, companyID)
	if _, err := iLedger.ImpairAssetContext(ctx, uuid.New(), covMoneyRaw("1", "USD"), uuid.Nil, asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	if _, err := iLedger.ImpairAssetContext(ctx, uuid.New(), covMoneyRaw("1", "USD"), uuid.New(), asOf); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
	a := r2Asset(companyID)
	a.PendingOperation = "X"
	if err := iRepo.SaveFixedAsset(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := iLedger.ImpairAssetContext(ctx, a.ID, covMoneyRaw("1", "USD"), uuid.New(), asOf); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("err=%v", err)
	}
	b := r2Asset(companyID)
	if err := iRepo.SaveFixedAsset(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err := iLedger.ImpairAssetContext(ctx, b.ID, covMoneyRaw("1", "EUR"), uuid.New(), asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	if _, err := iLedger.ImpairAssetContext(ctx, b.ID, covMoneyRaw("-1", "USD"), uuid.New(), asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
}

func TestR2FinalAssetScheduleAndParity(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	asOf := covDate(5)
	repo := NewMemoryRepository()
	ledger := NewFixedAssetLedgerForCompany(repo, nil, companyID)

	// SaveAsset branches
	pub, err := publicFixedAsset(r2Asset(companyID))
	if err != nil {
		t.Fatal(err)
	}
	pub.CompanyID = apitypes.CompanyID(companyID)
	pub.ID = uuid.New().String()
	pub.NetBookValue = apitypes.Money{} // empty net book triggers derivation
	if err := ledger.SaveAsset(ctx, apitypes.CompanyID(companyID), pub); err != nil {
		t.Fatalf("err=%v", err)
	}
	// get/list company mismatch
	if _, err := ledger.ListAssets(ctx, apitypes.CompanyID(uuid.New())); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("err=%v", err)
	}
	if _, err := ledger.GetAsset(ctx, apitypes.CompanyID(uuid.New()), pub.ID); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("err=%v", err)
	}

	// ListAssets filters by company and sorts; include other company
	other := r2Asset(uuid.New())
	if err := repo.SaveFixedAsset(ctx, other); err != nil {
		t.Fatal(err)
	}
	list, err := ledger.ListAssets(ctx, apitypes.CompanyID(companyID))
	if err != nil || len(list) < 1 {
		t.Fatalf("list=%d err=%v", len(list), err)
	}

	// subledgerParityTotal branches
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{lineErr: errors.New("x")}, companyID, uuid.New(), LineReceivable, "USD", asOf)
	if err == nil {
		t.Fatal("expected err")
	}
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{assetErr: errors.New("x")}, companyID, uuid.New(), LineFixedAsset, "USD", asOf)
	if err == nil {
		t.Fatal("expected err")
	}
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{itemErr: errors.New("x")}, companyID, uuid.New(), LineBank, "USD", asOf)
	if err == nil {
		t.Fatal("expected err")
	}
	// receivable/payable filters: closed, different company/control/kind, posting date after asOf, zero currency mismatch ignored
	controlID := uuid.New()
	total, err := subledgerParityTotal(ctx, &r2ParityRepo{lines: []OpenLine{
		{CompanyID: uuid.New(), ControlAccountID: controlID, Kind: LineReceivable, ResidualAmount: covMoneyRaw("1", "USD")},
		{CompanyID: companyID, ControlAccountID: uuid.New(), Kind: LineReceivable, ResidualAmount: covMoneyRaw("1", "USD")},
		{CompanyID: companyID, ControlAccountID: controlID, Kind: LinePayable, ResidualAmount: covMoneyRaw("1", "USD")},
		{CompanyID: companyID, ControlAccountID: controlID, Kind: LineReceivable, Closed: true, ResidualAmount: covMoneyRaw("1", "USD")},
		{CompanyID: companyID, ControlAccountID: controlID, Kind: LineReceivable, ResidualAmount: covMoneyRaw("1", "USD"), PostingDate: asOf.Add(24 * time.Hour)},
		{CompanyID: companyID, ControlAccountID: controlID, Kind: LineReceivable, ResidualAmount: covMoneyRaw("5", "USD"), PostingDate: covDate(1)},
	}}, companyID, controlID, LineReceivable, "USD", asOf)
	if err != nil || !total.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("total=%s err=%v", total, err)
	}

	// fixed asset branches
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{assets: []FixedAsset{
		{CompanyID: companyID, AssetAccountID: controlID, CurrentBookValue: covMoneyRaw("1", "USD"), DisposedAt: &asOf},
		{CompanyID: companyID, AssetAccountID: controlID, CurrentBookValue: covMoneyRaw("2", "USD")},
	}}, companyID, controlID, LineFixedAsset, "USD", asOf)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{assets: []FixedAsset{{CompanyID: companyID, AssetAccountID: controlID, CurrentBookValue: covMoneyRaw("2", "EUR")}}}, companyID, controlID, LineFixedAsset, "USD", asOf)
	if !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}

	// bank branches
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{items: []BankItem{
		{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("1", "USD"), Date: asOf, Status: BankItemMatched},
		{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("1", "USD"), Date: asOf.Add(24 * time.Hour), Status: BankItemPending},
		{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("2", "USD"), Date: asOf, Status: BankItemPending},
	}}, companyID, controlID, LineBank, "USD", asOf)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	_, err = subledgerParityTotal(ctx, &r2ParityRepo{items: []BankItem{{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("2", "EUR"), Date: asOf, Status: BankItemPending}}}, companyID, controlID, LineBank, "USD", asOf)
	if !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}

	_ = financialtypes.Money{}
}
