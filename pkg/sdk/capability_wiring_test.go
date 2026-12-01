package sdk_test

import (
	"context"
	"testing"
	"time"

	apisubledger "github.com/osmai4603-collab/accounting_engine/pkg/api/v1/subledger"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/sdk"
	publicsubledger "github.com/osmai4603-collab/accounting_engine/pkg/spi/subledger"
	"github.com/osmai4603-collab/accounting_engine/storage/memory"
	"github.com/shopspring/decimal"
)

type wiringReceivableStore struct {
	listCalls int
}

func (s *wiringReceivableStore) SaveReceivable(context.Context, types.CompanyID, apisubledger.Receivable) error {
	return nil
}

func (s *wiringReceivableStore) GetReceivable(context.Context, types.CompanyID, string) (apisubledger.Receivable, error) {
	return apisubledger.Receivable{}, nil
}

func (s *wiringReceivableStore) ListReceivables(context.Context, types.CompanyID, string) ([]apisubledger.Receivable, error) {
	s.listCalls++
	return nil, nil
}

type wiringPayableStore struct{}

func (s *wiringPayableStore) SavePayable(context.Context, types.CompanyID, apisubledger.Payable) error {
	return nil
}

func (s *wiringPayableStore) GetPayable(context.Context, types.CompanyID, string) (apisubledger.Payable, error) {
	return apisubledger.Payable{}, nil
}

func (s *wiringPayableStore) ListPayables(context.Context, types.CompanyID, string) ([]apisubledger.Payable, error) {
	return nil, nil
}

type wiringBalanceReader struct{}

func (wiringBalanceReader) GetAccountBalance(context.Context, types.CompanyID, types.AccountID, time.Time, string) (decimal.Decimal, error) {
	return decimal.Zero, nil
}

func TestBuildWiresSubledgerARAPCapability(t *testing.T) {
	ctx := context.Background()
	driver := memory.New()
	receivables := &wiringReceivableStore{}

	engine, err := sdk.NewBuilder(
		sdk.WithStoragePorts(driver.Ports()),
		sdk.WithSubledgerARAP(publicsubledger.ARAPStores{
			Receivables: receivables,
			Payables:    &wiringPayableStore{},
			Balance:     wiringBalanceReader{},
		}),
		sdk.WithRequiredCapabilities(sdk.BootstrapSubledgers),
	).Build(ctx)
	if err != nil {
		t.Fatalf("Build with AR/AP: %v", err)
	}
	defer engine.Close()

	service, err := sdk.SubledgerARAP(engine)
	if err != nil {
		t.Fatalf("SubledgerARAP: %v", err)
	}
	if service == nil {
		t.Fatal("SubledgerARAP returned a nil service")
	}
	if _, err := service.ListReceivables(ctx, types.NewCompanyID(), ""); err != nil {
		t.Fatalf("ListReceivables through wired service: %v", err)
	}
	if receivables.listCalls != 1 {
		t.Fatalf("ListReceivables calls = %d, want 1", receivables.listCalls)
	}
}
