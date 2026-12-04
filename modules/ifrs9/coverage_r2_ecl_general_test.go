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

func TestR2ECLValidationAndEngineErrors(t *testing.T) {
	config := testConfig()
	zero, err := types.Zero(config.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewEngine(Config{Currency: "ZZZ"}, testPortfolioSource(nil), testAllowanceSource(zero)); err == nil {
		t.Fatal("expected invalid currency error from NewEngine")
	}
	if _, err := NewEngine(config, nil, testAllowanceSource(zero)); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("NewEngine without portfolio = %v, want %v", err, ErrDependenciesRequired)
	}
	var nilEngine *Engine
	if _, err := nilEngine.Calculate(context.Background(), testAsOf()); !errors.Is(err, ErrDependenciesRequired) {
		t.Fatalf("nil Engine.Calculate = %v, want %v", err, ErrDependenciesRequired)
	}
	engine, err := NewEngine(config, testPortfolioSource(nil), testAsOfAllowanceSource(zero))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Calculate(context.Background(), time.Time{}); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("zero-date Engine.Calculate = %v, want ErrInvalidDate", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Calculate(canceled, testAsOf()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Engine.Calculate = %v, want context.Canceled", err)
	}

	unknownBucket := config
	unknownBucket.ProvisionMatrix = map[AgingBucket]decimal.Decimal{
		AgingCurrent: decimal.Zero, Aging1To30: decimal.Zero, Aging31To60: decimal.Zero,
		Aging61To90: decimal.Zero, AgingOver90: decimal.Zero,
		AgingBucket("unknown"): decimal.Zero,
	}
	if err := unknownBucket.Validate(); !errors.Is(err, ErrInvalidConfiguration) {
		t.Fatalf("unknown aging bucket = %v, want ErrInvalidConfiguration", err)
	}
	missingRate := config
	missingRate.ProvisionMatrix = map[AgingBucket]decimal.Decimal{}
	if err := missingRate.Validate(); !errors.Is(err, ErrMissingRate) {
		t.Fatalf("missing matrix rate = %v, want ErrMissingRate", err)
	}
}

func TestR2ECLCalculateErrorBranches(t *testing.T) {
	config := testConfig()
	zero, err := types.Zero(config.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Calculate(testAsOf(), Config{Currency: "ZZZ"}, nil, zero); err == nil {
		t.Fatal("expected invalid configuration error from Calculate")
	}
	euroAllowance := mustMoney(t, "1", "EUR")
	if _, err := Calculate(testAsOf(), config, nil, euroAllowance); !errors.Is(err, ErrInvalidAllowance) {
		t.Fatalf("Euro allowance = %v, want ErrInvalidAllowance", err)
	}
	negativeAllowance, err := types.NewMoney(decimal.NewFromInt(-1), config.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Calculate(testAsOf(), config, nil, negativeAllowance); !errors.Is(err, ErrInvalidAllowance) {
		t.Fatalf("negative allowance = %v, want ErrInvalidAllowance", err)
	}

	base := testExposure(config.CompanyID, testAsOf(), "100")
	invalid := base
	invalid.Receivable.ID = uuid.Nil
	if _, err := Calculate(testAsOf(), config, []Exposure{invalid}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("nil receivable ID = %v, want ErrInvalidExposure", err)
	}
	wrongCompany := base
	wrongCompany.Receivable.CompanyID = uuid.New()
	if _, err := Calculate(testAsOf(), config, []Exposure{wrongCompany}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("wrong company = %v, want ErrInvalidExposure", err)
	}
	noDueDate := base
	noDueDate.Receivable.DueDate = time.Time{}
	if _, err := Calculate(testAsOf(), config, []Exposure{noDueDate}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("missing due date = %v, want ErrInvalidExposure", err)
	}
	wrongCurrency := base
	wrongCurrency.Receivable.ResidualAmount = mustMoney(t, "100", "EUR")
	if _, err := Calculate(testAsOf(), config, []Exposure{wrongCurrency}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("wrong exposure currency = %v, want ErrInvalidExposure", err)
	}
	negativeResidual := base
	negativeResidual.Receivable.ResidualAmount, err = types.NewMoney(decimal.NewFromInt(-1), config.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Calculate(testAsOf(), config, []Exposure{negativeResidual}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("negative residual = %v, want ErrInvalidExposure", err)
	}
	if _, err := Calculate(testAsOf(), config, []Exposure{base, base}, zero); !errors.Is(err, ErrInvalidExposure) {
		t.Fatalf("duplicate exposure = %v, want ErrInvalidExposure", err)
	}

	allowance10 := mustMoney(t, "10", "USD")
	recovery, err := Calculate(testAsOf(), config, []Exposure{base}, allowance10)
	if err != nil {
		t.Fatal(err)
	}
	if recovery.Adjustment.Amount().StringFixed(2) != "-9.00" || recovery.JournalEntry == nil {
		t.Fatalf("recovery result = %+v", recovery)
	}
	if got := agingBucket(-1); got != AgingCurrent {
		t.Fatalf("agingBucket(-1) = %s, want current", got)
	}
}

type r2ErrorPD struct{}
type r2ErrorLGD struct{}
type r2FailingDiscount struct{}

var errR2RiskModel = errors.New("r2 risk model failure")

func (r2ErrorPD) ProbabilityOfDefault(GeneralExposure, time.Duration) (decimal.Decimal, error) {
	return decimal.Zero, errR2RiskModel
}

func (r2ErrorLGD) LossGivenDefault(GeneralExposure) (decimal.Decimal, error) {
	return decimal.Zero, errR2RiskModel
}

func (r2FailingDiscount) EIRDiscount(decimal.Decimal, time.Duration) (decimal.Decimal, error) {
	return decimal.Zero, errR2RiskModel
}

func r2GeneralExposure() GeneralExposure {
	return GeneralExposure{
		ID: uuid.New(), Stage: Stage1,
		LedgerBalance: mustMoneyNoTest("900", "USD"), UndrawnCommitments: mustMoneyNoTest("100", "USD"),
		RemainingLife: 365 * 24 * time.Hour, EffectiveInterestRate: decimal.Zero,
	}
}

func mustMoneyNoTest(value, currency string) types.Money {
	money, err := types.NewMoneyFromString(value, currency)
	if err != nil {
		panic(err)
	}
	return money
}

func TestR2GeneralECLValidationErrors(t *testing.T) {
	if _, err := CalculateGeneralECL(time.Time{}, nil, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("zero asOf = %v, want ErrInvalidDate", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), nil, nil, fixedLGD{}, nil); !errors.Is(err, ErrRiskModelRequired) {
		t.Fatalf("missing PD model = %v, want ErrRiskModelRequired", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), nil, pdByHorizon{}, nil, nil); !errors.Is(err, ErrRiskModelRequired) {
		t.Fatalf("missing LGD model = %v, want ErrRiskModelRequired", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), nil, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("no exposures = %v, want ErrInvalidGeneralExposure", err)
	}

	exposure := r2GeneralExposure()
	invalid := exposure
	invalid.ID = uuid.Nil
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{invalid}, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("nil exposure ID = %v, want ErrInvalidGeneralExposure", err)
	}
	invalidStage := exposure
	invalidStage.Stage = Stage("unknown")
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{invalidStage}, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("invalid stage = %v, want ErrInvalidGeneralExposure", err)
	}
	noLife := exposure
	noLife.RemainingLife = 0
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{noLife}, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("zero life = %v, want ErrInvalidGeneralExposure", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure, exposure}, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("duplicate exposure = %v, want ErrInvalidGeneralExposure", err)
	}
	eurExposure := exposure
	eurExposure.LedgerBalance = mustMoney(t, "900", "EUR")
	eurExposure.UndrawnCommitments = mustMoney(t, "100", "EUR")
	eurExposure.ID = uuid.New()
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure, eurExposure}, pdByHorizon{}, fixedLGD{}, nil); !errors.Is(err, types.ErrCurrencyMismatch) {
		t.Fatalf("mixed currency = %v, want ErrCurrencyMismatch", err)
	}

	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure}, r2ErrorPD{}, fixedLGD{}, nil); !errors.Is(err, errR2RiskModel) {
		t.Fatalf("PD model error = %v", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure}, pdByHorizon{}, r2ErrorLGD{}, nil); !errors.Is(err, errR2RiskModel) {
		t.Fatalf("LGD model error = %v", err)
	}
	failingDiscount := EIRDiscount(r2FailingDiscount{}.EIRDiscount)
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{exposure}, pdByHorizon{}, fixedLGD{}, failingDiscount); !errors.Is(err, errR2RiskModel) {
		t.Fatalf("discount error = %v", err)
	}

	badPD := exposure
	badPD.EAD = mustMoney(t, "1000", "USD")
	badPD.LedgerBalance = types.Money{}
	badPD.UndrawnCommitments = types.Money{}
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{badPD}, scenarioPD(decimal.RequireFromString("1.1")), fixedLGD{}, nil); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("PD above one = %v, want ErrInvalidRiskEstimate", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{badPD}, pdByHorizon{}, scenarioLGD(decimal.NewFromInt(-1)), nil); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("negative LGD = %v, want ErrInvalidRiskEstimate", err)
	}
	if _, err := CalculateGeneralECL(testAsOf(), []GeneralExposure{badPD}, pdByHorizon{}, fixedLGD{}, func(decimal.Decimal, time.Duration) (decimal.Decimal, error) {
		return decimal.Zero, nil
	}); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("non-positive discount = %v, want ErrInvalidRiskEstimate", err)
	}
}

type r2FixedPD struct{ pd decimal.Decimal }

func (m r2FixedPD) ProbabilityOfDefault(GeneralExposure, time.Duration) (decimal.Decimal, error) {
	return m.pd, nil
}

type r2FixedLGD struct{ lgd decimal.Decimal }

func (m r2FixedLGD) LossGivenDefault(GeneralExposure) (decimal.Decimal, error) {
	return m.lgd, nil
}

func scenarioPD(pd decimal.Decimal) PDModel    { return r2FixedPD{pd: pd} }
func scenarioLGD(lgd decimal.Decimal) LGDModel { return r2FixedLGD{lgd: lgd} }

func TestR2GeneralEADAndScenarioModelErrors(t *testing.T) {
	exposure := r2GeneralExposure()
	partial := exposure
	partial.UndrawnCommitments = types.Money{}
	if _, err := generalExposureEAD(partial); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("partial ledger balance = %v, want ErrInvalidGeneralExposure", err)
	}
	wrongCurrency := exposure
	wrongCurrency.UndrawnCommitments = mustMoney(t, "100", "EUR")
	if _, err := generalExposureEAD(wrongCurrency); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("EAD currency mismatch = %v, want ErrInvalidGeneralExposure", err)
	}
	mismatch := exposure
	mismatch.EAD = mustMoney(t, "999", "USD")
	if _, err := generalExposureEAD(mismatch); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("EAD mismatch = %v, want ErrInvalidGeneralExposure", err)
	}
	eadOnly := exposure
	eadOnly.LedgerBalance = types.Money{}
	eadOnly.UndrawnCommitments = types.Money{}
	eadOnly.EAD = mustMoney(t, "1000", "USD")
	ead, err := generalExposureEAD(eadOnly)
	if err != nil || !ead.Equal(eadOnly.EAD) {
		t.Fatalf("EAD-only exposure = %+v, %v", ead, err)
	}
	eadOnly.EAD, err = types.NewMoney(decimal.NewFromInt(-1), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generalExposureEAD(eadOnly); !errors.Is(err, ErrInvalidGeneralExposure) {
		t.Fatalf("negative EAD = %v, want ErrInvalidGeneralExposure", err)
	}
	if _, err := DiscountAtEIR(decimal.NewFromInt(-1), 365*24*time.Hour); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("zero compounding base = %v, want ErrInvalidRiskEstimate", err)
	}

	if _, err := (ScenarioPDModel{}).ProbabilityOfDefault(exposure, 365*24*time.Hour); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("empty scenario model = %v, want ErrInvalidRiskEstimate", err)
	}
	badScenario := ScenarioPDModel{Scenarios: []PDScenario{{
		Name: "base", Weight: decimal.NewFromInt(2),
		PD12Month: decimal.Zero, PDLifetime: decimal.Zero,
	}}}
	if _, err := badScenario.ProbabilityOfDefault(exposure, 365*24*time.Hour); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("invalid scenario weight = %v, want ErrInvalidRiskEstimate", err)
	}
	shortWeights := ScenarioPDModel{Scenarios: []PDScenario{{
		Name: "base", Weight: decimal.RequireFromString("0.5"),
		PD12Month: decimal.Zero, PDLifetime: decimal.Zero,
	}}}
	if _, err := shortWeights.ProbabilityOfDefault(exposure, 365*24*time.Hour); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("weights below one = %v, want ErrInvalidRiskEstimate", err)
	}
	invalidPD := ScenarioPDModel{Scenarios: []PDScenario{{
		Name: "base", Weight: decimal.NewFromInt(1),
		PD12Month: decimal.NewFromInt(-1), PDLifetime: decimal.Zero,
	}}}
	if _, err := invalidPD.ProbabilityOfDefault(exposure, 365*24*time.Hour); !errors.Is(err, ErrInvalidRiskEstimate) {
		t.Fatalf("invalid scenario PD = %v, want ErrInvalidRiskEstimate", err)
	}
}
