package masterdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
)

type softCloseErrorReader struct {
	Reader
	period        FiscalPeriod
	year          FiscalYear
	periodErr     error
	yearErr       error
	adjustmentErr error
}

func (r softCloseErrorReader) GetPeriodForDate(context.Context, types.CompanyID, time.Time) (FiscalPeriod, error) {
	return r.period, r.periodErr
}

func (r softCloseErrorReader) GetFiscalYear(context.Context, types.CompanyID, types.FiscalYearID) (FiscalYear, error) {
	return r.year, r.yearErr
}

func (r softCloseErrorReader) GetPeriodByNumber(
	context.Context,
	types.CompanyID,
	types.FiscalYearID,
	int,
) (FiscalPeriod, error) {
	return FiscalPeriod{}, r.adjustmentErr
}

func TestValidateAdjustmentPeriodForPostingWithSoftCloseBranches(t *testing.T) {
	ctx := context.Background()
	companyID := types.NewCompanyID()
	year, periods := GenerateFiscalYear(companyID, time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC))
	regular := periods[11]
	adjustment := periods[12]
	date := time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)
	periodNumber := 13

	t.Run("period lookup error", func(t *testing.T) {
		sentinel := errors.New("period lookup failed")
		reader := softCloseErrorReader{periodErr: sentinel}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, sentinel) {
			t.Fatalf("period lookup error = %v, want sentinel", err)
		}
	})

	t.Run("invalid normal period", func(t *testing.T) {
		reader := softCloseErrorReader{period: FiscalPeriod{}}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, ErrInvalidAdjustmentPeriod) {
			t.Fatalf("invalid normal period error = %v, want ErrInvalidAdjustmentPeriod", err)
		}
	})

	t.Run("fiscal year lookup error", func(t *testing.T) {
		sentinel := errors.New("fiscal year lookup failed")
		reader := softCloseErrorReader{period: regular, yearErr: sentinel}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, sentinel) {
			t.Fatalf("fiscal year lookup error = %v, want sentinel", err)
		}
	})

	t.Run("invalid fiscal year data", func(t *testing.T) {
		badYear := year
		badYear.ID = types.FiscalYearID{}
		reader := softCloseErrorReader{period: regular, year: badYear}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, ErrInvalidFiscalPeriod) {
			t.Fatalf("invalid fiscal year data error = %v, want ErrInvalidFiscalPeriod", err)
		}
	})

	t.Run("date outside fiscal year", func(t *testing.T) {
		badYear := year
		badYear.StartDate = date.Add(time.Hour)
		reader := softCloseErrorReader{period: regular, year: badYear}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, ErrInvalidFiscalPeriod) {
			t.Fatalf("date outside fiscal year error = %v, want ErrInvalidFiscalPeriod", err)
		}
	})

	t.Run("invalid states", func(t *testing.T) {
		badYear := year
		badYear.State = FiscalYearState("bogus")
		reader := softCloseErrorReader{period: regular, year: badYear}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, ErrInvalidFiscalPeriod) {
			t.Fatalf("invalid fiscal year state error = %v, want ErrInvalidFiscalPeriod", err)
		}
	})

	t.Run("adjustment lookup error", func(t *testing.T) {
		sentinel := errors.New("adjustment lookup failed")
		reader := softCloseErrorReader{period: regular, year: year, adjustmentErr: sentinel}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, sentinel) {
			t.Fatalf("adjustment lookup error = %v, want sentinel", err)
		}
	})

	t.Run("closed adjustment period", func(t *testing.T) {
		closed := adjustment
		closed.State = PeriodSoftClosed
		reader := overrideFiscalReader{
			year:        year,
			regular:     regular,
			adjustments: map[int]FiscalPeriod{periodNumber: closed},
		}
		_, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, false)
		if !errors.Is(err, ErrClosedPeriod) {
			t.Fatalf("closed adjustment period error = %v, want ErrClosedPeriod", err)
		}
	})

	t.Run("soft closed year and period allowed", func(t *testing.T) {
		softYear := year
		softYear.State = FiscalYearSoftClosed
		softRegular := regular
		softRegular.State = PeriodSoftClosed
		softAdjustment := adjustment
		softAdjustment.State = PeriodSoftClosed
		reader := overrideFiscalReader{
			year:        softYear,
			regular:     softRegular,
			adjustments: map[int]FiscalPeriod{periodNumber: softAdjustment},
		}
		period, err := ValidateAdjustmentPeriodForPostingWithSoftClose(ctx, reader, companyID, date, periodNumber, true)
		if err != nil {
			t.Fatalf("soft-closed adjustment posting: %v", err)
		}
		if period.ID != softAdjustment.ID {
			t.Fatalf("period ID = %s, want %s", period.ID, softAdjustment.ID)
		}
	})
}
