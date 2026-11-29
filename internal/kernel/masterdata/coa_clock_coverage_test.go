package masterdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
)

func TestValidateCanPostToAccountWithClockRequiresClock(t *testing.T) {
	if err := ValidateCanPostToAccountWithClock(context.Background(), nil,
		types.NewCompanyID(), types.NewAccountID(), nil); !errors.Is(err, ErrClockRequired) {
		t.Fatalf("nil clock error = %v, want ErrClockRequired", err)
	}

	reader := newMockReader()
	companyID, accountID := types.NewCompanyID(), types.NewAccountID()
	reader.accounts[accountID] = Account{
		ID:            accountID,
		CompanyID:     companyID,
		Code:          "1000",
		Name:          "Cash",
		IsActive:      true,
		EffectiveFrom: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	clock := fixedClock{at: time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC)}
	if err := ValidateCanPostToAccountWithClock(context.Background(), reader, companyID, accountID, clock); err != nil {
		t.Fatalf("deterministic current-date validation: %v", err)
	}
}
