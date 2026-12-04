package ifrs9

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func TestR2IFRS9UnitWrappers(t *testing.T) {
	config := testConfig()
	zero, err := types.Zero(config.Currency)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := NewUnit(Config{}, nil, nil); err == nil {
		t.Fatal("expected invalid configuration error from NewUnit")
	}
	if _, err := NewUnit(config, nil, nil); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("NewUnit without dependencies = %v, want %v", err, ErrDependenciesRequired)
	}
	unit, err := NewUnit(config, testPortfolioSource(nil), testAsOfAllowanceSource(zero))
	if err != nil || unit == nil || unit.engine == nil {
		t.Fatalf("NewUnit = %+v, %v", unit, err)
	}

	var nilUnit *Unit
	if _, err := nilUnit.Calculate(context.Background(), testAsOf()); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("nil Unit.Calculate = %v, want %v", err, ErrDependenciesRequired)
	}
	if _, err := (&Unit{}).Calculate(context.Background(), testAsOf()); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("empty Unit.Calculate = %v, want %v", err, ErrDependenciesRequired)
	}
	result, err := unit.Calculate(context.Background(), testAsOf())
	if err != nil || !result.AsOf.Equal(testAsOf().UTC()) {
		t.Fatalf("Unit.Calculate = %+v, %v", result, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := unit.Calculate(canceled, testAsOf()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Unit.Calculate = %v, want context.Canceled", err)
	}
	if _, err := unit.Calculate(context.Background(), time.Time{}); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("zero-date Unit.Calculate = %v, want ErrInvalidDate", err)
	}

	generalUnit := NewGeneralUnit()
	if generalUnit == nil || generalUnit.engine != nil {
		t.Fatalf("NewGeneralUnit = %+v", generalUnit)
	}
	exposure := GeneralExposure{
		ID: uuid.New(), Stage: Stage1,
		LedgerBalance: measurementMoney(t, "900"), UndrawnCommitments: measurementMoney(t, "100"),
		RemainingLife: 2 * 365 * 24 * time.Hour, EffectiveInterestRate: decimal.Zero,
	}
	general, err := generalUnit.CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure}, pdByHorizon{}, fixedLGD{}, nil)
	if err != nil {
		t.Fatalf("Unit.CalculateGeneralECL = %v", err)
	}
	if got := general.RequiredECL.Amount().StringFixed(2); got != "50.00" {
		t.Fatalf("general ECL = %s, want 50.00", got)
	}
	if _, err := nilUnit.CalculateGeneralECL(testAsOf(), nil, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("nil Unit.CalculateGeneralECL = %v, want %v", err, ErrDependenciesRequired)
	}
	if _, err := generalUnit.CalculateGeneralECL(time.Time{}, nil, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("zero-date Unit.CalculateGeneralECL = %v, want ErrInvalidDate", err)
	}
}

func TestR2IFRS9ModuleScheduledJobsAndClose(t *testing.T) {
	module := &Module{}
	if err := module.RunScheduledJobs(context.Background(), nil); err != nil {
		t.Fatalf("RunScheduledJobs = %v", err)
	}
	if err := module.Close(context.Background()); err != nil {
		t.Fatalf("Close = %v", err)
	}
}
