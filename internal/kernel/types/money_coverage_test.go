package types

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestValidateExchangeRatePrecisionBranches(t *testing.T) {
	tests := []struct {
		name string
		rate decimal.Decimal
		want error
	}{
		{name: "valid", rate: decimal.RequireFromString("3.75")},
		{name: "valid internal scale", rate: decimal.RequireFromString("1.123456789012")},
		{name: "zero", rate: decimal.Zero, want: ErrInvalidAmount},
		{name: "negative", rate: decimal.RequireFromString("-1"), want: ErrInvalidAmount},
		{name: "representation scale", rate: decimal.New(1, -29), want: ErrAmountExceedsPrecision},
		{name: "exponent above integer bound", rate: decimal.New(1, 29), want: ErrAmountExceedsPrecision},
		{name: "significant digits", rate: decimal.RequireFromString("1.2345678901234567890123456789"), want: ErrAmountExceedsPrecision},
		{name: "integer digits", rate: decimal.RequireFromString("100000000000000000000000000000"), want: ErrAmountExceedsPrecision},
		{name: "fraction beyond internal scale", rate: decimal.RequireFromString("1.1234567890123"), want: ErrAmountExceedsPrecision},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateExchangeRatePrecision(tc.rate)
			if tc.want == nil && err != nil {
				t.Fatalf("ValidateExchangeRatePrecision(%s) = %v, want nil", tc.rate, err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("ValidateExchangeRatePrecision(%s) = %v, want %v", tc.rate, err, tc.want)
			}
		})
	}
}

func TestHasSubMinorUnitFractionFailsClosed(t *testing.T) {
	if (Money{}).HasSubMinorUnitFraction() {
		t.Fatal("zero-value Money must not report a sub-minor-unit fraction")
	}
	unknownCurrency := Money{amount: decimal.RequireFromString("1.001"), currency: "ZZZZ"}
	if unknownCurrency.HasSubMinorUnitFraction() {
		t.Fatal("Money with unknown currency must not report a sub-minor-unit fraction")
	}
	if _, err := unknownCurrency.HasSubMinorUnitFractionChecked(); !errors.Is(err, ErrInvalidCurrency) {
		t.Fatalf("unknown currency checked error = %v, want ErrInvalidCurrency", err)
	}
}

func TestRoundForPostingCheckedSuccess(t *testing.T) {
	got, err := mustMoney(t, "10.005", "USD").RoundForPostingChecked()
	if err != nil {
		t.Fatalf("RoundForPostingChecked: %v", err)
	}
	if got.Currency() != "USD" || !got.Amount().Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("RoundForPostingChecked = %s %s, want 10.00 USD", got.Amount(), got.Currency())
	}
}
