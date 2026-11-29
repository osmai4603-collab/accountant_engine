package policy

import (
	"errors"
	"testing"
	"time"

	apiTypes "github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
)

func TestFingerprintCheckedRejectsInvalidPostingPolicy(t *testing.T) {
	companyID := apiTypes.NewCompanyID()
	effectiveDate := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	currency := CurrencyPolicy{
		CompanyID:          companyID,
		EffectiveDate:      effectiveDate,
		FunctionalCurrency: "USD",
	}

	if _, err := FingerprintChecked(PostingPolicy{}, currency); !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("invalid posting policy error = %v, want ErrInvalidPolicy", err)
	}
}
