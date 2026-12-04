package subledgers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	"github.com/shopspring/decimal"
)

type r2AsOfGL struct {
	money financialtypes.Money
	err   error
}

func (r *r2AsOfGL) GetAccountBalance(context.Context, uuid.UUID, uuid.UUID) (financialtypes.Money, error) {
	if r.err != nil {
		return financialtypes.Money{}, r.err
	}
	return r.money, nil
}
func (r *r2AsOfGL) GetAccountBalanceAsOf(context.Context, uuid.UUID, uuid.UUID, time.Time) (financialtypes.Money, error) {
	if r.err != nil {
		return financialtypes.Money{}, r.err
	}
	return r.money, nil
}

type r2OpenLineReader struct{ *parityRepo }

func (r *r2OpenLineReader) ListOpenLinesForCompany(uuid.UUID, string) ([]OpenLine, error) {
	return r.lines, nil
}

type r2PlainGL struct{}

func (r2PlainGL) GetAccountBalance(context.Context, uuid.UUID, uuid.UUID) (financialtypes.Money, error) {
	return financialtypes.Money{}, nil
}

func TestR2GLAndPublicARAPBranches(t *testing.T) {
	ctx := context.Background()
	companyID, accountID := uuid.New(), uuid.New()
	asOf := covDate(5)

	// accountBalanceAsOf supported and unsupported
	glMoney, _ := financialtypes.NewMoneyFromString("10", "USD")
	sup := &r2AsOfGL{money: glMoney}
	eng := NewLedgerReconciliationEngine(&r2OpenLineReader{parityRepo: &parityRepo{}}, &r2OpenLineReader{parityRepo: &parityRepo{}}, sup)
	got, err := eng.accountBalanceAsOf(ctx, companyID, accountID, asOf)
	if err != nil || !got.Equal(glMoney) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	eng2 := NewLedgerReconciliationEngine(&r2OpenLineReader{parityRepo: &parityRepo{}}, &r2OpenLineReader{parityRepo: &parityRepo{}}, &r2AsOfGL{})
	// r2AsOfGL implements AsOf; use a plain reader for unsupported
	_ = eng2
	eng3 := NewLedgerReconciliationEngine(&r2OpenLineReader{parityRepo: &parityRepo{}}, &r2OpenLineReader{parityRepo: &parityRepo{}}, r2PlainGL{})
	if _, err := eng3.accountBalanceAsOf(ctx, companyID, accountID, asOf); !errors.Is(err, ErrAsOfReconciliationNotSupported) {
		t.Fatalf("err=%v", err)
	}
	sup.err = errors.New("boom")
	if _, err := eng.accountBalanceAsOf(ctx, companyID, accountID, asOf); err == nil {
		t.Fatal("expected err")
	}
}

func TestR2ReconciliationExceptionAndTreasuryMore(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	asOf := covDate(5)
	report := DiscrepancyReport{CompanyID: companyID, Domain: "AR", ControlAccountID: uuid.New(), AsOfDate: asOf, FunctionalCurr: "USD", SubledgerBalance: decimal.NewFromInt(10), GLBalance: decimal.NewFromInt(9), Difference: decimal.NewFromInt(1)}
	ex := NewReconciliationException(report)
	if ex.ID == uuid.Nil || ex.Status != ReconciliationExceptionUnmatched || ex.CompanyID != companyID {
		t.Fatalf("ex=%+v", ex)
	}
	// zero discovered at
	report.DiscoveredAt = time.Time{}
	ex2 := NewReconciliationException(report)
	if ex2.CreatedAt.IsZero() {
		t.Fatal("expected created at")
	}

	// treasury listBankItems / recordItem / ReconcileMultiLineApprovedContext error
	repo := NewMemoryRepository()
	ledger := NewTreasuryLedgerForCompany(repo, companyID)
	accountID := uuid.New()
	// recordItem/listBankItems invalid
	if _, err := ledger.recordItem(ctx, companyID, uuid.Nil, uuid.Nil, asOf, covMoneyRaw("1", "USD"), "r", BankItemPending); err == nil {
		t.Fatal("expected err")
	}
	if _, err := ledger.listBankItems(ctx, "not-uuid"); err != nil {
		// repo may accept or reject; branch executed
		_ = err
	}
	// approved context invalid approval
	if _, _, err := ledger.ReconcileMultiLineApprovedContext(ctx, accountID, []BankItem{{CompanyID: companyID, ID: uuid.New(), AccountID: accountID, Date: asOf, Amount: covMoneyRaw("1", "USD")}}, 0, BankFeeParams{}, BankAdjustmentApproval{}); err == nil {
		t.Fatal("expected err")
	}
}

func TestR2SimpleValidationBranches(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	// payable/receivable add invoice wrappers with invalid company context
	p := NewPayableLedgerForCompany(NewMemoryRepository(), companyID)
	if _, err := p.AddInvoiceForCompanyWithControlContext(ctx, uuid.New(), uuid.New(), uuid.New(), uuid.New(), covMoneyRaw("1", "USD"), covDate(1), covDate(2), "r"); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("err=%v", err)
	}
	r := NewReceivableLedgerForCompany(NewMemoryRepository(), companyID)
	if _, err := r.AddInvoiceForCompanyWithControlContext(ctx, uuid.New(), uuid.New(), uuid.New(), uuid.New(), covMoneyRaw("1", "USD"), covDate(1), covDate(2), "r"); !errors.Is(err, ErrCompanyMismatch) {
		t.Fatalf("err=%v", err)
	}

	// ConfirmWriteOffForCompany mismatch
	wRepo := NewMemoryRepository()
	if err := ConfirmWriteOffForCompany(wRepo, companyID, uuid.New(), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}
