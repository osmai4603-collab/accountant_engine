package policy

import (
	"errors"
	"testing"
	"time"

	apiTypes "github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
)

func TestNormalizedPolicyTimeZeroAndUTC(t *testing.T) {
	if got := normalizedPolicyTime(time.Time{}); !got.IsZero() {
		t.Fatalf("normalizedPolicyTime(zero) = %s, want zero time", got)
	}

	local := time.Date(2026, time.January, 2, 10, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	got := normalizedPolicyTime(local)
	if got.Location() != time.UTC {
		t.Fatalf("normalizedPolicyTime location = %v, want UTC", got.Location())
	}
	if !got.Equal(local) || got.Hour() != 8 {
		t.Fatalf("normalizedPolicyTime = %s, want 08:30 UTC", got)
	}
}

func TestClearCompanyPoliciesRemovesBothPolicyKinds(t *testing.T) {
	engine := NewPolicyEngine()
	companyID, otherCompanyID := apiTypes.NewCompanyID(), apiTypes.NewCompanyID()
	effectiveDate := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	asOf := effectiveDate.Add(24 * time.Hour)

	postingPolicy := PostingPolicy{
		CompanyID:         companyID,
		EffectiveDate:     effectiveDate,
		MaxBackdatingDays: 0,
	}
	currencyPolicy := CurrencyPolicy{
		CompanyID:          companyID,
		EffectiveDate:      effectiveDate,
		FunctionalCurrency: "USD",
	}
	otherPostingPolicy := postingPolicy
	otherPostingPolicy.CompanyID = otherCompanyID
	otherCurrencyPolicy := currencyPolicy
	otherCurrencyPolicy.CompanyID = otherCompanyID

	for _, policy := range []PostingPolicy{postingPolicy, otherPostingPolicy} {
		if err := engine.SetPolicy(policy); err != nil {
			t.Fatalf("SetPolicy(%+v): %v", policy, err)
		}
	}
	for _, policy := range []CurrencyPolicy{currencyPolicy, otherCurrencyPolicy} {
		if err := engine.SetCurrencyPolicy(policy); err != nil {
			t.Fatalf("SetCurrencyPolicy(%+v): %v", policy, err)
		}
	}

	engine.ClearCompanyPolicies(companyID)

	if _, err := engine.PostingPolicyFor(companyID, asOf); !errors.Is(err, ErrPolicyNotFound) {
		t.Fatalf("posting policy after clear = %v, want ErrPolicyNotFound", err)
	}
	if _, err := engine.CurrencyPolicyFor(companyID, asOf); !errors.Is(err, ErrPolicyNotFound) {
		t.Fatalf("currency policy after clear = %v, want ErrPolicyNotFound", err)
	}
	if _, err := engine.PostingPolicyFor(otherCompanyID, asOf); err != nil {
		t.Fatalf("unrelated posting policy was cleared: %v", err)
	}
	if _, err := engine.CurrencyPolicyFor(otherCompanyID, asOf); err != nil {
		t.Fatalf("unrelated currency policy was cleared: %v", err)
	}
	if err := engine.SetPolicy(postingPolicy); err != nil {
		t.Fatalf("re-register policy after clear: %v", err)
	}

	(*PolicyEngine)(nil).ClearCompanyPolicies(companyID)
}
