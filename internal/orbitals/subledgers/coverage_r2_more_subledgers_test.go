package subledgers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	posting "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
	apitypes "github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func r2Asset(companyID uuid.UUID) FixedAsset {
	cost := covMoneyRaw("1200", "USD")
	zero := covMoneyRaw("0", "USD")
	return FixedAsset{
		CompanyID: companyID, ID: uuid.New(), HistoricalCost: cost, SalvageValue: zero,
		UsefulLifeMonths: 12, RemainingUsefulLifeMonths: 12, Method: StraightLine,
		InServiceDate: covDate(1), AccumulatedDepreciation: zero, AccumulatedImpairment: zero,
		CurrentBookValue: cost, RevaluationAdjustment: zero, RevaluationSurplus: zero,
		AssetAccountID: uuid.New(), AccumulatedAccountID: uuid.New(), ExpenseAccountID: uuid.New(),
		ImpairmentAccountID: uuid.New(), DisposalGainAccountID: uuid.New(),
		DisposalLossAccountID: uuid.New(), CWIPAccountID: uuid.New(),
		DisposalCashAccountID: uuid.New(),
	}
}

func TestR2AssetScheduleAndStore(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	companyID := uuid.New()
	ledger := NewFixedAssetLedgerForCompany(repo, nil, companyID)
	asset := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, asset); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.GetAsset(ctx, apitypes.CompanyID(uuid.Nil), asset.ID.String()); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("expected company mismatch")
	}
	if _, err := ledger.GetAsset(ctx, apitypes.CompanyID(companyID), "bad"); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("expected invalid id")
	}
	got, err := ledger.GetAsset(ctx, apitypes.CompanyID(companyID), asset.ID.String())
	if err != nil || got.ID != asset.ID.String() {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	list, err := ledger.ListAssets(ctx, apitypes.CompanyID(companyID))
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if _, err := ledger.ListAssets(ctx, apitypes.CompanyID(uuid.New())); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("expected mismatch")
	}
	// SaveAsset new
	pub, err := publicFixedAsset(asset)
	if err != nil {
		t.Fatal(err)
	}
	pub.ID = uuid.New().String()
	pub.CompanyID = apitypes.CompanyID(companyID)
	if err := ledger.SaveAsset(ctx, apitypes.CompanyID(companyID), pub); err != nil {
		t.Fatalf("save asset: %v", err)
	}
	if err := ledger.SaveAsset(ctx, apitypes.CompanyID(companyID), pub); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected exists: %v", err)
	}
	bad := pub
	bad.Status = "bogus"
	bad.ID = uuid.New().String()
	if err := ledger.SaveAsset(ctx, apitypes.CompanyID(companyID), bad); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("expected invalid status: %v", err)
	}
	cwip := pub
	cwip.Status = "cwip"
	cwip.ID = uuid.New().String()
	if err := ledger.SaveAsset(ctx, apitypes.CompanyID(companyID), cwip); err == nil {
		t.Fatal("expected cwip save error")
	}

	// ComputeMonthlyDepreciation branches
	zeroMoney, _ := apitypes.Zero("USD")
	_, err = ledger.ComputeMonthlyDepreciation(pub)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	db := pub
	db.DepreciationMethod = string(DecliningBalance)
	if _, err := ledger.ComputeMonthlyDepreciation(db); err != nil {
		t.Fatalf("declining: %v", err)
	}
	badDep := pub
	badDep.DepreciationMethod = "bogus"
	if _, err := ledger.ComputeMonthlyDepreciation(badDep); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	badAccum := pub
	badAccum.AccumulatedDep = zeroMoney
	badAccum.NetBookValue = apitypes.Money{}
	badAccum.SalvageValue = pub.AcquisitionCost
	badAccum.AccumulatedDep = pub.AcquisitionCost
	if _, err := ledger.ComputeMonthlyDepreciation(badAccum); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
}

func TestR2ParityHelpers(t *testing.T) {
	ctx := context.Background()
	companyID, controlID := uuid.New(), uuid.New()
	asOf := covDate(10)
	repo := &parityRepo{
		lines: []OpenLine{{CompanyID: companyID, ControlAccountID: controlID, Kind: LineReceivable, ResidualAmount: covMoneyRaw("10", "USD"), FunctionalResidualAmount: covMoneyRaw("10", "USD"), PostingDate: covDate(1)}},
	}
	bal := &fixedBalanceReader{balance: decimal.NewFromInt(10)}
	ev, err := AssertSubledgerParity(ctx, repo, bal, companyID, controlID, LineReceivable, "USD", asOf)
	if err != nil || !ev.Reconciled {
		t.Fatalf("ev=%+v err=%v", ev, err)
	}
	if _, err := AssertSubledgerParity(nil, repo, bal, companyID, controlID, LineReceivable, "USD", asOf); err == nil {
		t.Fatal("expected nil ctx error")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AssertSubledgerParity(cancelled, repo, bal, companyID, controlID, LineReceivable, "USD", asOf); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if _, err := AssertSubledgerParity(ctx, repo, bal, uuid.Nil, controlID, LineReceivable, "USD", asOf); !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}
	if _, err := AssertSubledgerParity(ctx, nil, bal, companyID, controlID, LineReceivable, "USD", asOf); !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}
	bal.balance = decimal.NewFromInt(9)
	if _, err := AssertSubledgerParity(ctx, repo, bal, companyID, controlID, LineReceivable, "USD", asOf); !errors.Is(err, ErrSubledgerParityMismatch) {
		t.Fatalf("err=%v", err)
	}
	// unsupported kind
	bal.balance = decimal.Zero
	if _, err := AssertSubledgerParity(ctx, repo, bal, companyID, controlID, LineKind("bad"), "USD", asOf); !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}

	// subledgerParityTotal branches
	if total, err := subledgerParityTotal(ctx, &parityRepo{assets: []FixedAsset{{CompanyID: companyID, AssetAccountID: controlID, CurrentBookValue: covMoneyRaw("5", "USD")}}}, companyID, controlID, LineFixedAsset, "USD", asOf); err != nil || !total.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("total=%s err=%v", total, err)
	}
	if _, err := subledgerParityTotal(ctx, &parityRepo{assets: []FixedAsset{{CompanyID: companyID, AssetAccountID: controlID, CurrentBookValue: covMoneyRaw("5", "EUR")}}}, companyID, controlID, LineFixedAsset, "USD", asOf); !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}
	if total, err := subledgerParityTotal(ctx, &parityRepo{items: []BankItem{{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("3", "USD"), Date: covDate(1), Status: BankItemPending}}}, companyID, controlID, LineBank, "USD", asOf); err != nil || !total.Equal(decimal.NewFromInt(3)) {
		t.Fatalf("total=%s err=%v", total, err)
	}
	if _, err := subledgerParityTotal(ctx, &parityRepo{items: []BankItem{{CompanyID: companyID, AccountID: controlID, Amount: covMoneyRaw("3", "EUR"), Date: covDate(1), Status: BankItemPending}}}, companyID, controlID, LineBank, "USD", asOf); !errors.Is(err, ErrSubledgerParityUnsupported) {
		t.Fatalf("err=%v", err)
	}
	if _, err := subledgerParityTotal(ctx, &parityRepo{err: errors.New("boom")}, companyID, controlID, LineReceivable, "USD", asOf); err == nil {
		t.Fatal("expected error")
	}

	// parityAmount branches
	if _, ok := parityAmount(covMoneyRaw("1", "USD"), covMoneyRaw("1", "USD"), "USD", asOf, asOf.Add(24*time.Hour)); ok {
		t.Fatal("future posting should be excluded")
	}
	if amt, ok := parityAmount(financialtypes.Money{}, covMoneyRaw("2", "USD"), "USD", asOf, covDate(1)); !ok || !amt.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("amt=%s ok=%v", amt, ok)
	}
	if _, ok := parityAmount(financialtypes.Money{}, covMoneyRaw("2", "EUR"), "USD", asOf, covDate(1)); ok {
		t.Fatal("currency mismatch")
	}
}

func TestR2FixedAssetOperationDraftAndCWIPBranches(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	repo := NewMemoryRepository()
	ledger := NewFixedAssetLedgerForCompany(repo, nil, companyID)
	asset := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, asset); err != nil {
		t.Fatal(err)
	}
	entry := posting.JournalEntry{ID: uuid.New(), CompanyID: companyID, Status: posting.EntryDraft}
	updated := asset
	updated.PendingOperation = FixedAssetOperationDisposal
	updated.PendingOperationEntryID = entry.ID
	entry.DocumentReference = disposalReferencePrefix(asset.ID) + "x"
	if err := ValidateFixedAssetOperationDraft(asset, updated, entry); err != nil {
		t.Fatalf("draft disposal valid: %v", err)
	}
	entry.DocumentReference = "bad"
	if err := ValidateFixedAssetOperationDraft(asset, updated, entry); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	// CWIP draft
	cwip := r2Asset(companyID)
	cwip.IsCWIP = true
	cwip.CurrentBookValue = covMoneyRaw("100", "USD")
	updatedCWIP := cwip
	updatedCWIP.IsCWIP = false
	updatedCWIP.PendingOperation = FixedAssetOperationCWIPCapitalization
	updatedCWIP.PendingOperationEntryID = entry.ID
	entry.DocumentReference = cwipCapitalizationReference(cwip.ID, entry.ID)
	if err := ValidateFixedAssetOperationDraft(cwip, updatedCWIP, entry); err != nil {
		t.Fatalf("cwip draft: %v", err)
	}

	// CapitalizeCWIPContext
	if err := repo.SaveFixedAsset(ctx, cwip); err != nil {
		t.Fatal(err)
	}
	journalID := uuid.New()
	draft, err := ledger.CapitalizeCWIPContext(ctx, cwip.ID, journalID, covDate(2))
	if err != nil {
		t.Fatalf("capitalize: %v", err)
	}
	if draft.DocumentReference != cwipCapitalizationReference(cwip.ID, draft.ID) {
		t.Fatalf("draft=%+v", draft)
	}
	if _, err := ledger.CapitalizeCWIPContext(ctx, cwip.ID, journalID, covDate(2)); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("expected pending/invalid: %v", err)
	}
	// invalid cases
	bad := r2Asset(companyID)
	bad.IsCWIP = false
	if err := repo.SaveFixedAsset(ctx, bad); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.CapitalizeCWIPContext(ctx, bad.ID, journalID, covDate(2)); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}

	// ConfirmCWIPCapitalizationContext
	repo2 := NewMemoryRepository()
	ledger2 := NewFixedAssetLedgerForCompany(repo2, nil, companyID)
	cwip2 := r2Asset(companyID)
	cwip2.IsCWIP = true
	cwip2.CurrentBookValue = covMoneyRaw("100", "USD")
	if err := repo2.SaveFixedAsset(ctx, cwip2); err != nil {
		t.Fatal(err)
	}
	d2, err := ledger2.CapitalizeCWIPContext(ctx, cwip2.ID, uuid.New(), covDate(3))
	if err != nil {
		t.Fatal(err)
	}
	// post draft into repo so confirm can read it
	repo2.mu.Lock()
	p := d2
	p.Status = posting.EntryPosted
	repo2.drafts[p.ID] = p
	repo2.mu.Unlock()
	if err := ledger2.ConfirmCWIPCapitalizationContext(ctx, cwip2.ID, p.ID); err != nil {
		t.Fatalf("confirm cwip: %v", err)
	}
	got2, _ := repo2.GetFixedAsset(ctx, companyID, cwip2.ID)
	if got2.IsCWIP || got2.CWIPAccountID != uuid.Nil || got2.PendingOperation != "" {
		t.Fatalf("got=%+v", got2)
	}
	if err := ledger2.ConfirmCWIPCapitalizationContext(ctx, cwip2.ID, p.ID); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
}

func TestR2DepreciationAndImpairmentContextBranches(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	repo := NewMemoryRepository()
	ledger := NewFixedAssetLedgerForCompany(repo, nil, companyID)
	asset := r2Asset(companyID)
	asset.InServiceDate = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := repo.SaveFixedAsset(ctx, asset); err != nil {
		t.Fatal(err)
	}
	journalID := uuid.New()
	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	// MonthlyDepreciationContext
	draft, amt, err := ledger.MonthlyDepreciationContext(ctx, asset.ID, journalID, asOf)
	if err != nil || draft.Status != posting.EntryDraft || amt.Amount().IsZero() {
		t.Fatalf("draft=%+v amt=%v err=%v", draft, amt, err)
	}
	// save draft as posted for confirm branch expectations? ConfirmDepreciationContext checks posted entry in repo via confirmAssetMutation
	repo.mu.Lock()
	posted := draft
	posted.Status = posting.EntryPosted
	repo.drafts[posted.ID] = posted
	repo.mu.Unlock()
	if err := ledger.ConfirmDepreciationContext(ctx, asset.ID, posted.ID, amt, asOf); err != nil {
		t.Fatalf("confirm dep: %v", err)
	}
	// duplicate period
	if _, _, err := ledger.MonthlyDepreciationContext(ctx, asset.ID, journalID, asOf); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("err=%v", err)
	}
	if err := ledger.ConfirmDepreciationContext(ctx, asset.ID, posted.ID, amt, asOf); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("err=%v", err)
	}
	// before last depreciation
	if _, _, err := ledger.MonthlyDepreciationContext(ctx, asset.ID, journalID, time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	// disposed
	disposed := r2Asset(companyID)
	dt := covDate(5)
	disposed.DisposedAt = &dt
	if err := repo.SaveFixedAsset(ctx, disposed); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ledger.MonthlyDepreciationContext(ctx, disposed.ID, journalID, asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	if err := ledger.ConfirmDepreciationContext(ctx, disposed.ID, uuid.New(), covMoneyRaw("1", "USD"), asOf); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}

	// ImpairAssetContext
	imp := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, imp); err != nil {
		t.Fatal(err)
	}
	entry, err := ledger.ImpairAssetContext(ctx, imp.ID, covMoneyRaw("100", "USD"), uuid.New(), covDate(2))
	if err != nil {
		t.Fatalf("impair: %v", err)
	}
	if !strings.HasPrefix(entry.DocumentReference, impairmentReferencePrefix(imp.ID)) {
		t.Fatalf("ref=%s", entry.DocumentReference)
	}
	// create a fresh asset with pending operation by preparing impairment draft directly
	imp2 := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, imp2); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ImpairAssetContext(ctx, imp2.ID, covMoneyRaw("50", "USD"), uuid.New(), covDate(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ImpairAssetContext(ctx, imp2.ID, covMoneyRaw("10", "USD"), uuid.New(), covDate(3)); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("err=%v", err)
	}
	badAmt := r2Asset(companyID)
	if err := repo.SaveFixedAsset(ctx, badAmt); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.ImpairAssetContext(ctx, badAmt.ID, covMoneyRaw("0", "USD"), uuid.New(), covDate(2)); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
	if _, err := ledger.ImpairAssetContext(ctx, badAmt.ID, covMoneyRaw("10", "EUR"), uuid.New(), covDate(2)); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}

	// depreciationUpdate/component zero branch: asOf before in-service yields zero expense.
	noDep := r2Asset(companyID)
	beforeService := noDep.InServiceDate.AddDate(0, 0, -1)
	if _, _, err := depreciationUpdate(noDep, beforeService); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("err=%v", err)
	}
}

func TestR2ReconcileMultiLineContextBranches(t *testing.T) {
	ctx := context.Background()
	companyID, accountID := uuid.New(), uuid.New()
	repo := NewMemoryRepository()
	ledger := NewTreasuryLedgerForCompany(repo, companyID)
	date := covDate(2)
	if _, err := ledger.RecordItemWithJournalContext(ctx, accountID, uuid.New(), date, covMoneyRaw("100", "USD"), "R1", BankItemPending); err != nil {
		t.Fatal(err)
	}
	stmt := []BankItem{{CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: date, Amount: covMoneyRaw("100", "USD")}}
	match, draft, err := ledger.ReconcileMultiLineContext(ctx, accountID, stmt, 0, BankFeeParams{})
	if err != nil || draft != nil || len(match.LedgerItemIDs) != 1 {
		t.Fatalf("match=%+v draft=%v err=%v", match, draft, err)
	}

	// invalid inputs
	if _, _, err := ledger.ReconcileMultiLineContext(nil, accountID, stmt, 0, BankFeeParams{}); !errors.Is(err, ErrInvalidOpenLine) {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := ledger.ReconcileMultiLineContext(ctx, uuid.Nil, stmt, 0, BankFeeParams{}); !errors.Is(err, ErrInvalidOpenLine) {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := ledger.ReconcileMultiLineContext(ctx, accountID, nil, 0, BankFeeParams{}); !errors.Is(err, ErrInvalidOpenLine) {
		t.Fatalf("err=%v", err)
	}
	badStmt := []BankItem{{CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: date, Amount: covMoneyRaw("100", "USD")}, {CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: date, Amount: covMoneyRaw("100", "EUR")}}
	if _, _, err := ledger.ReconcileMultiLineContext(ctx, accountID, badStmt, 0, BankFeeParams{}); !errors.Is(err, ErrMixedCurrencyReconciliation) {
		t.Fatalf("err=%v", err)
	}
	dupStmt := []BankItem{{CompanyID: companyID, ID: stmt[0].ID, AccountID: accountID, Date: date, Amount: covMoneyRaw("1", "USD")}, {CompanyID: companyID, ID: stmt[0].ID, AccountID: accountID, Date: date, Amount: covMoneyRaw("1", "USD")}}
	if _, _, err := ledger.ReconcileMultiLineContext(ctx, accountID, dupStmt, 0, BankFeeParams{}); !errors.Is(err, ErrInvalidOpenLine) {
		t.Fatalf("err=%v", err)
	}
	zeroStmt := []BankItem{{CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: date, Amount: covMoneyRaw("0", "USD")}}
	if _, _, err := ledger.ReconcileMultiLineContext(ctx, accountID, zeroStmt, 0, BankFeeParams{}); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("err=%v", err)
	}

	// fee requires approval
	repo2 := NewMemoryRepository()
	ledger2 := NewTreasuryLedgerForCompany(repo2, companyID)
	if _, err := ledger2.RecordItemWithJournalContext(ctx, accountID, uuid.New(), date, covMoneyRaw("100", "USD"), "R2", BankItemPending); err != nil {
		t.Fatal(err)
	}
	feeStmt := []BankItem{{CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: date, Amount: covMoneyRaw("98", "USD")}}
	if _, _, err := ledger2.ReconcileMultiLineContext(ctx, accountID, feeStmt, 0, BankFeeParams{JournalID: uuid.New(), FeeAccountID: uuid.New(), BankAccountID: accountID, Date: date}); !errors.Is(err, ErrBankAdjustmentApprovalRequired) {
		t.Fatalf("err=%v", err)
	}
	// approved
	repo3 := NewMemoryRepository()
	ledger3 := NewTreasuryLedgerForCompany(repo3, companyID)
	if _, err := ledger3.RecordItemWithJournalContext(ctx, accountID, uuid.New(), date, covMoneyRaw("100", "USD"), "R3", BankItemPending); err != nil {
		t.Fatal(err)
	}
	match, draft, err = ledger3.ReconcileMultiLineApprovedContext(ctx, accountID, feeStmt, 0, BankFeeParams{JournalID: uuid.New(), FeeAccountID: uuid.New(), BankAccountID: accountID, Date: date}, BankAdjustmentApproval{ApprovalID: "A1", ApprovedBy: "u", Reason: "r", ApprovedAt: date})
	if err != nil || draft == nil || !match.BankFeesAmount.Equal(covMoneyRaw("2", "USD")) {
		t.Fatalf("match=%+v draft=%v err=%v", match, draft, err)
	}
}
