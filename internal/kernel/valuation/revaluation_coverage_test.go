package valuation

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/journal"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/posting"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
	"github.com/shopspring/decimal"
)

func TestNewRevaluationEngineWithDepsStoresInjectedDependencies(t *testing.T) {
	provider := fixedRateProvider{rate: decimal.NewFromInt(1)}
	validator := posting.EntryValidatorAdapter{}
	builder := posting.ReversalBuilderAdapter{}

	engine := NewRevaluationEngineWithDeps(provider, validator, builder)
	if engine == nil || engine.provider == nil || engine.validator == nil || engine.reversalBuilder == nil {
		t.Fatalf("NewRevaluationEngineWithDeps returned incomplete engine: %+v", engine)
	}
}

func TestRevaluationReferenceIDBranches(t *testing.T) {
	accountID := types.NewAccountID()
	date := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	got, err := RevaluationReferenceID(FXResult{AccountID: accountID, Currency: " usd "}, date)
	if err != nil {
		t.Fatalf("RevaluationReferenceID: %v", err)
	}
	want := "FX-REVAL-" + accountID.String() + "-USD-2026-12-31"
	if got != want {
		t.Fatalf("RevaluationReferenceID = %q, want %q", got, want)
	}
	if strings.HasSuffix(got, "usd-2026-12-31") {
		t.Fatalf("RevaluationReferenceID did not normalize currency: %q", got)
	}

	if _, err := RevaluationReferenceID(FXResult{Currency: "USD"}, date); !errors.Is(err, ErrInvalidPosition) {
		t.Fatalf("missing account error = %v, want ErrInvalidPosition", err)
	}
	if _, err := RevaluationReferenceID(FXResult{AccountID: accountID, Currency: "USD"}, time.Time{}); !errors.Is(err, ErrInvalidPosition) {
		t.Fatalf("zero date error = %v, want ErrInvalidPosition", err)
	}
	if _, err := RevaluationReferenceID(FXResult{AccountID: accountID, Currency: "ZZZZ"}, date); !errors.Is(err, types.ErrInvalidCurrency) {
		t.Fatalf("unknown currency error = %v, want ErrInvalidCurrency", err)
	}
}

func TestBuildRevaluationReversalWithAndAtBranches(t *testing.T) {
	date := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	reversalDate := date.AddDate(0, 1, 0)
	now := date.Add(2 * time.Hour)
	accountID := types.NewAccountID()
	accounts := FXJournalAccounts{
		CompanyID:        types.NewCompanyID(),
		JournalID:        types.NewJournalID(),
		UnrealizedGainID: types.NewAccountID(),
		UnrealizedLossID: types.NewAccountID(),
	}
	entry, err := GenerateRevaluationEntryAt(FXResult{
		AccountID:  accountID,
		Currency:   "USD",
		Difference: mustValuationMoney(t, "500.00", "SAR"),
		IsGain:     true,
	}, accounts, date, now)
	if err != nil {
		t.Fatal(err)
	}
	entry.Status = journal.EntryPosted

	if _, err := BuildRevaluationReversalWith(nil, entry, reversalDate, "actor", "reason", now); !errors.Is(err, ErrReversalBuilderRequired) {
		t.Fatalf("nil builder error = %v, want ErrReversalBuilderRequired", err)
	}

	provider := fixedRateProvider{rate: decimal.NewFromInt(1)}
	engine := NewRevaluationEngineWithDeps(provider, posting.EntryValidatorAdapter{}, posting.ReversalBuilderAdapter{})
	reversal, err := engine.BuildRevaluationReversalAt(entry, reversalDate, "actor", "reason", now)
	if err != nil {
		t.Fatalf("BuildRevaluationReversalAt: %v", err)
	}
	if reversal.ReversalOfID == nil || *reversal.ReversalOfID != entry.ID {
		t.Fatalf("reversal link = %v, want %s", reversal.ReversalOfID, entry.ID)
	}

	if _, err := (*RevaluationEngine)(nil).BuildRevaluationReversalAt(entry, reversalDate, "actor", "reason", now); !errors.Is(err, ErrReversalBuilderRequired) {
		t.Fatalf("nil engine error = %v, want ErrReversalBuilderRequired", err)
	}
	nilBuilderEngine := NewRevaluationEngineWithDeps(provider, posting.EntryValidatorAdapter{}, nil)
	if _, err := nilBuilderEngine.BuildRevaluationReversalAt(entry, reversalDate, "actor", "reason", now); !errors.Is(err, ErrReversalBuilderRequired) {
		t.Fatalf("nil engine builder error = %v, want ErrReversalBuilderRequired", err)
	}
}
