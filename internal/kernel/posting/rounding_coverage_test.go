package posting

import (
	"errors"
	"testing"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/journal"
	"github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
	"github.com/shopspring/decimal"
)

func TestRoundEntryRejectsCrossLineFunctionalCurrencyMismatch(t *testing.T) {
	usd := makeMoney(t, "100.00", "USD")
	zeroUSD := makeMoney(t, "0", "USD")
	eur := makeMoney(t, "90.00", "EUR")
	zeroEUR := makeMoney(t, "0", "EUR")
	entry := journal.JournalEntry{
		ID: types.NewJournalEntryID(),
		Lines: []journal.EntryLine{
			{
				ID:                  types.NewJournalEntryLineID(),
				AccountID:           types.NewAccountID(),
				TransactionAmount:   usd,
				TransactionCurrency: "USD",
				ExchangeRate:        decimal.NewFromInt(1),
				FunctionalDebit:     usd,
				FunctionalCredit:    zeroUSD,
			},
			{
				ID:                  types.NewJournalEntryLineID(),
				AccountID:           types.NewAccountID(),
				TransactionAmount:   eur,
				TransactionCurrency: "EUR",
				ExchangeRate:        decimal.NewFromInt(1),
				FunctionalDebit:     zeroEUR,
				FunctionalCredit:    eur,
			},
		},
	}

	if err := RoundEntryWithRoundingPolicy(&entry, types.NewAccountID(), nil); !errors.Is(err, types.ErrCurrencyMismatch) {
		t.Fatalf("cross-line currency mismatch error = %v, want types.ErrCurrencyMismatch", err)
	}
}

func TestRoundEntryRequiresIDForResidualSettlement(t *testing.T) {
	debit := makeMoney(t, "10.005", "USD")
	secondDebit := makeMoney(t, "10.005", "USD")
	credit := makeMoney(t, "20.010", "USD")
	zero := makeMoney(t, "0", "USD")
	entry := journal.JournalEntry{
		Lines: []journal.EntryLine{
			{
				ID:                  types.NewJournalEntryLineID(),
				AccountID:           types.NewAccountID(),
				TransactionAmount:   debit,
				TransactionCurrency: "USD",
				ExchangeRate:        decimal.NewFromInt(1),
				FunctionalDebit:     debit,
				FunctionalCredit:    zero,
			},
			{
				ID:                  types.NewJournalEntryLineID(),
				AccountID:           types.NewAccountID(),
				TransactionAmount:   secondDebit,
				TransactionCurrency: "USD",
				ExchangeRate:        decimal.NewFromInt(1),
				FunctionalDebit:     secondDebit,
				FunctionalCredit:    zero,
			},
			{
				ID:                  types.NewJournalEntryLineID(),
				AccountID:           types.NewAccountID(),
				TransactionAmount:   credit,
				TransactionCurrency: "USD",
				ExchangeRate:        decimal.NewFromInt(1),
				FunctionalDebit:     zero,
				FunctionalCredit:    credit,
			},
		},
	}

	if err := RoundEntryWithRoundingPolicy(&entry, types.NewAccountID(), nil); !errors.Is(err, ErrRoundingEntryIDRequired) {
		t.Fatalf("residual without entry ID error = %v, want ErrRoundingEntryIDRequired", err)
	}
}
