package ifrs16

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/reporting"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

// SaleAndLeasebackInput captures seller-lessee sale-and-leaseback terms (IFRS 16.98-103).
type SaleAndLeasebackInput struct {
	ContractID            uuid.UUID
	AssetCarryingAmount   decimal.Decimal
	AssetFairValue        decimal.Decimal
	SaleProceeds          decimal.Decimal
	LeaseLiabilityPV      decimal.Decimal
	MarketLeasePaymentsPV decimal.Decimal
	OffMarketBasis        SaleAndLeasebackOffMarketBasis
	TransferSatisfied     bool // IFRS 15 sale criteria satisfied
	Currency              string
	EffectiveDate         time.Time
}

type SaleAndLeasebackOffMarketBasis string

const (
	OffMarketSalePriceBasis SaleAndLeasebackOffMarketBasis = "sale_price_vs_fair_value"
	OffMarketLeasePVBasis   SaleAndLeasebackOffMarketBasis = "contractual_vs_market_lease_pv"
)

type SaleAndLeasebackAssessmentEvidence struct {
	TransferAssessmentSource     string
	TransferAssessmentReference  string
	TransferAssessmentDate       time.Time
	TransferDecisionRationale    string
	FairValueSource              string
	FairValueReference           string
	FairValueAssessmentDate      time.Time
	MarketLeasePVSource          string
	MarketLeasePVReference       string
	MarketLeasePVAssessmentDate  time.Time
	OffMarketAssessmentReference string
}

type SaleAndLeasebackResult struct {
	TransferSatisfied       bool
	ROUAsset                decimal.Decimal
	LeaseLiability          decimal.Decimal
	GainLossRecognized      decimal.Decimal
	FinancingLiability      decimal.Decimal
	SaleProceedsAtFairValue decimal.Decimal
	OffMarketAdjustment     decimal.Decimal // Positive is additional financing; negative is a lease prepayment.
	AdditionalFinancing     decimal.Decimal
	LeasePrepayment         decimal.Decimal
	OffMarketBasis          SaleAndLeasebackOffMarketBasis
	AssessmentEvidence      *SaleAndLeasebackAssessmentEvidence
	Currency                string
}

// EvaluateSaleAndLeaseback measures seller-lessee ROU asset (retained proportion)
// and gain/loss on rights transferred (IFRS 16.100), or financing liability if not a sale (IFRS 16.103).
func EvaluateSaleAndLeaseback(in SaleAndLeasebackInput) (SaleAndLeasebackResult, error) {
	return evaluateSaleAndLeaseback(in, nil)
}

// EvaluateSaleAndLeasebackWithEvidence validates host assessments for the
// IFRS 15 transfer conclusion, asset fair value, and market lease payments.
// Paragraphs 100-102 require the sale-and-leaseback measurement to distinguish
// the retained right of use and to account for off-market terms separately.
func EvaluateSaleAndLeasebackWithEvidence(
	in SaleAndLeasebackInput,
	evidence SaleAndLeasebackAssessmentEvidence,
) (SaleAndLeasebackResult, error) {
	if in.ContractID == uuid.Nil || in.EffectiveDate.IsZero() ||
		strings.TrimSpace(evidence.TransferAssessmentSource) == "" ||
		strings.TrimSpace(evidence.TransferAssessmentReference) == "" ||
		evidence.TransferAssessmentDate.IsZero() || evidence.TransferAssessmentDate.After(in.EffectiveDate) ||
		strings.TrimSpace(evidence.TransferDecisionRationale) == "" {
		return SaleAndLeasebackResult{}, errors.New("ifrs16: dated transfer assessment evidence is required")
	}
	if in.TransferSatisfied {
		if strings.TrimSpace(evidence.FairValueSource) == "" || strings.TrimSpace(evidence.FairValueReference) == "" ||
			evidence.FairValueAssessmentDate.IsZero() || evidence.FairValueAssessmentDate.After(in.EffectiveDate) ||
			strings.TrimSpace(evidence.MarketLeasePVSource) == "" || strings.TrimSpace(evidence.MarketLeasePVReference) == "" ||
			evidence.MarketLeasePVAssessmentDate.IsZero() || evidence.MarketLeasePVAssessmentDate.After(in.EffectiveDate) ||
			strings.TrimSpace(evidence.OffMarketAssessmentReference) == "" {
			return SaleAndLeasebackResult{}, errors.New("ifrs16: fair value, market lease payment, and off-market evidence are required")
		}
		if in.MarketLeasePaymentsPV.IsNegative() || !in.MarketLeasePaymentsPV.IsPositive() ||
			in.MarketLeasePaymentsPV.GreaterThan(in.AssetFairValue) ||
			(in.OffMarketBasis != OffMarketSalePriceBasis && in.OffMarketBasis != OffMarketLeasePVBasis) {
			return SaleAndLeasebackResult{}, errors.New("ifrs16: invalid market lease present value or off-market basis")
		}
	}
	evidence.TransferAssessmentSource = strings.TrimSpace(evidence.TransferAssessmentSource)
	evidence.TransferAssessmentReference = strings.TrimSpace(evidence.TransferAssessmentReference)
	evidence.TransferDecisionRationale = strings.TrimSpace(evidence.TransferDecisionRationale)
	evidence.FairValueSource = strings.TrimSpace(evidence.FairValueSource)
	evidence.FairValueReference = strings.TrimSpace(evidence.FairValueReference)
	evidence.MarketLeasePVSource = strings.TrimSpace(evidence.MarketLeasePVSource)
	evidence.MarketLeasePVReference = strings.TrimSpace(evidence.MarketLeasePVReference)
	evidence.OffMarketAssessmentReference = strings.TrimSpace(evidence.OffMarketAssessmentReference)
	evidence.TransferAssessmentDate = evidence.TransferAssessmentDate.UTC()
	evidence.FairValueAssessmentDate = evidence.FairValueAssessmentDate.UTC()
	evidence.MarketLeasePVAssessmentDate = evidence.MarketLeasePVAssessmentDate.UTC()
	return evaluateSaleAndLeaseback(in, &evidence)
}

func evaluateSaleAndLeaseback(in SaleAndLeasebackInput, evidence *SaleAndLeasebackAssessmentEvidence) (SaleAndLeasebackResult, error) {
	if in.ContractID == uuid.Nil || strings.TrimSpace(in.Currency) == "" || in.EffectiveDate.IsZero() {
		return SaleAndLeasebackResult{}, errors.New("ifrs16: contract id, currency, and effective date are required")
	}
	if in.SaleProceeds.IsNegative() || in.LeaseLiabilityPV.IsNegative() || in.AssetCarryingAmount.IsNegative() {
		return SaleAndLeasebackResult{}, errors.New("ifrs16: sale proceeds, asset carrying amount, and lease liability must be non-negative")
	}
	for _, amount := range []decimal.Decimal{in.SaleProceeds, in.AssetCarryingAmount, in.LeaseLiabilityPV} {
		if _, err := types.NewMoney(amount, in.Currency); err != nil {
			return SaleAndLeasebackResult{}, err
		}
	}
	if !in.TransferSatisfied {
		result := SaleAndLeasebackResult{
			TransferSatisfied:  false,
			FinancingLiability: in.SaleProceeds,
			Currency:           in.Currency,
		}
		if evidence != nil {
			result.AssessmentEvidence = evidence
		}
		return result, nil
	}
	if in.AssetFairValue.LessThanOrEqual(decimal.Zero) || in.LeaseLiabilityPV.IsNegative() {
		return SaleAndLeasebackResult{}, errors.New("ifrs16: asset fair value must be positive")
	}
	if _, err := types.NewMoney(in.AssetFairValue, in.Currency); err != nil {
		return SaleAndLeasebackResult{}, err
	}
	marketPaymentsPV := in.MarketLeasePaymentsPV
	if marketPaymentsPV.IsNegative() {
		return SaleAndLeasebackResult{}, errors.New("ifrs16: market lease payment present value must be non-negative")
	}
	if marketPaymentsPV.IsZero() {
		marketPaymentsPV = in.LeaseLiabilityPV
	}
	if _, err := types.NewMoney(marketPaymentsPV, in.Currency); err != nil {
		return SaleAndLeasebackResult{}, err
	}
	retainedRatio := marketPaymentsPV.Div(in.AssetFairValue)
	if retainedRatio.GreaterThan(decimal.NewFromInt(1)) {
		if evidence != nil {
			return SaleAndLeasebackResult{}, errors.New("ifrs16: market lease payment present value exceeds asset fair value")
		}
		retainedRatio = decimal.NewFromInt(1) // Legacy path retained for compatibility.
	}
	minorUnits := int32(types.CurrencyMinorUnit(in.Currency))
	var offMarket decimal.Decimal
	basis := in.OffMarketBasis
	if basis == "" {
		basis = OffMarketSalePriceBasis
	}
	switch basis {
	case OffMarketSalePriceBasis:
		offMarket = in.SaleProceeds.Sub(in.AssetFairValue)
	case OffMarketLeasePVBasis:
		if in.MarketLeasePaymentsPV.IsZero() {
			return SaleAndLeasebackResult{}, errors.New("ifrs16: market lease payment present value is required for this basis")
		}
		offMarket = in.LeaseLiabilityPV.Sub(in.MarketLeasePaymentsPV)
	default:
		return SaleAndLeasebackResult{}, errors.New("ifrs16: unsupported off-market measurement basis")
	}
	offMarket = offMarket.Round(minorUnits)
	prepayment := decimal.Max(offMarket.Neg(), decimal.Zero)
	additionalFinancing := decimal.Max(offMarket, decimal.Zero)
	rou := in.AssetCarryingAmount.Mul(retainedRatio).Add(prepayment).Round(minorUnits)
	totalGain := in.AssetFairValue.Sub(in.AssetCarryingAmount)
	recognizedGain := totalGain.Mul(decimal.NewFromInt(1).Sub(retainedRatio)).Round(minorUnits)
	result := SaleAndLeasebackResult{
		TransferSatisfied:       true,
		ROUAsset:                rou,
		LeaseLiability:          in.LeaseLiabilityPV.Round(minorUnits),
		GainLossRecognized:      recognizedGain,
		SaleProceedsAtFairValue: in.SaleProceeds.Sub(offMarket).Round(minorUnits),
		OffMarketAdjustment:     offMarket,
		AdditionalFinancing:     additionalFinancing,
		LeasePrepayment:         prepayment,
		OffMarketBasis:          basis,
		Currency:                in.Currency,
	}
	if evidence != nil {
		result.AssessmentEvidence = evidence
	}
	return result, nil
}

type SubleaseClassification string

const (
	SubleaseOperating SubleaseClassification = "operating"
	SubleaseFinance   SubleaseClassification = "finance"
)

type SubleaseInput struct {
	SubleaseID           uuid.UUID
	HeadLeaseROUCarrying decimal.Decimal
	SubleaseReceiptsPV   decimal.Decimal
	ROUProportion        decimal.Decimal
	Classification       SubleaseClassification
	Currency             string
	EffectiveDate        time.Time
}

type SubleaseAssessmentEvidence struct {
	Source         string
	Reference      string
	AssessmentDate time.Time
	Rationale      string
}

type SubleaseResult struct {
	Classification     SubleaseClassification
	NetInvestment      decimal.Decimal
	ROUDerecognized    decimal.Decimal
	GainLossOnSublease decimal.Decimal
	ROUProportion      decimal.Decimal
	AssessmentEvidence *SubleaseAssessmentEvidence
	Currency           string
}

// ClassifyAndMeasureSublease measures an intermediate lessor's sublease (IFRS 16.B58).
func ClassifyAndMeasureSublease(in SubleaseInput) (SubleaseResult, error) {
	return classifyAndMeasureSublease(in, nil)
}

// ClassifyAndMeasureSubleaseWithEvidence stores the host's classification and
// derecognized right-of-use proportion for an intermediate lessor. It does not
// decide whether substantially all risks and rewards transfer.
func ClassifyAndMeasureSubleaseWithEvidence(
	in SubleaseInput,
	evidence SubleaseAssessmentEvidence,
) (SubleaseResult, error) {
	if strings.TrimSpace(evidence.Source) == "" || strings.TrimSpace(evidence.Reference) == "" ||
		evidence.AssessmentDate.IsZero() || in.EffectiveDate.IsZero() || evidence.AssessmentDate.After(in.EffectiveDate) ||
		strings.TrimSpace(evidence.Rationale) == "" || in.ROUProportion.IsNegative() ||
		in.ROUProportion.GreaterThan(decimal.NewFromInt(1)) {
		return SubleaseResult{}, errors.New("ifrs16: dated sublease classification and proportion evidence are required")
	}
	if in.Classification == SubleaseFinance && !in.ROUProportion.IsPositive() {
		return SubleaseResult{}, errors.New("ifrs16: finance sublease requires a positive host-assessed ROU proportion")
	}
	evidence.Source = strings.TrimSpace(evidence.Source)
	evidence.Reference = strings.TrimSpace(evidence.Reference)
	evidence.Rationale = strings.TrimSpace(evidence.Rationale)
	evidence.AssessmentDate = evidence.AssessmentDate.UTC()
	return classifyAndMeasureSublease(in, &evidence)
}

func classifyAndMeasureSublease(in SubleaseInput, evidence *SubleaseAssessmentEvidence) (SubleaseResult, error) {
	if in.SubleaseID == uuid.Nil || strings.TrimSpace(in.Currency) == "" {
		return SubleaseResult{}, errors.New("ifrs16: sublease id and currency are required")
	}
	if in.HeadLeaseROUCarrying.IsNegative() || in.SubleaseReceiptsPV.IsNegative() {
		return SubleaseResult{}, errors.New("ifrs16: sublease ROU and net investment values must be non-negative")
	}
	if _, err := types.NewMoney(in.HeadLeaseROUCarrying, in.Currency); err != nil {
		return SubleaseResult{}, err
	}
	if _, err := types.NewMoney(in.SubleaseReceiptsPV, in.Currency); err != nil {
		return SubleaseResult{}, err
	}
	proportion := in.ROUProportion
	if proportion.IsZero() {
		proportion = decimal.NewFromInt(1) // Legacy helper assumes the full head-lease ROU is subleased.
	}
	if proportion.IsNegative() || proportion.GreaterThan(decimal.NewFromInt(1)) {
		return SubleaseResult{}, errors.New("ifrs16: derecognized ROU proportion must be between 0 and 1")
	}
	minorUnits := int32(types.CurrencyMinorUnit(in.Currency))
	switch in.Classification {
	case SubleaseOperating:
		result := SubleaseResult{
			Classification: SubleaseOperating,
			Currency:       in.Currency,
		}
		if evidence != nil {
			result.AssessmentEvidence = evidence
		}
		return result, nil
	case SubleaseFinance:
		if evidence != nil && !in.SubleaseReceiptsPV.IsPositive() {
			return SubleaseResult{}, errors.New("ifrs16: finance sublease requires positive net investment")
		}
		derecognizedROU := in.HeadLeaseROUCarrying.Mul(proportion).Round(minorUnits)
		gainLoss := in.SubleaseReceiptsPV.Sub(derecognizedROU)
		result := SubleaseResult{
			Classification:     SubleaseFinance,
			NetInvestment:      in.SubleaseReceiptsPV,
			ROUDerecognized:    derecognizedROU,
			GainLossOnSublease: gainLoss,
			ROUProportion:      proportion,
			Currency:           in.Currency,
		}
		if evidence != nil {
			result.AssessmentEvidence = evidence
		}
		return result, nil
	default:
		return SubleaseResult{}, fmt.Errorf("ifrs16: unsupported sublease classification %q", in.Classification)
	}
}

type VariablePaymentInput struct {
	LeaseID             uuid.UUID
	BasePayment         decimal.Decimal
	LinkedToIndexOrRate bool
	InitialIndex        decimal.Decimal
	CurrentIndex        decimal.Decimal
	UsageVolume         decimal.Decimal
	UsageRate           decimal.Decimal
	Currency            string
}

type VariablePaymentResult struct {
	LeaseLiabilityIncluded decimal.Decimal
	PeriodExpensePL        decimal.Decimal
	Currency               string
}

// RemeasureVariablePayments separates index/rate-linked payments (included in
// lease liability under IFRS 16.27(b)) from usage/sales-linked payments (P&L under IFRS 16.38(b)).
func RemeasureVariablePayments(in VariablePaymentInput) (VariablePaymentResult, error) {
	if in.LeaseID == uuid.Nil || strings.TrimSpace(in.Currency) == "" {
		return VariablePaymentResult{}, errors.New("ifrs16: lease id and currency are required")
	}
	if in.LinkedToIndexOrRate {
		if in.InitialIndex.LessThanOrEqual(decimal.Zero) || in.CurrentIndex.LessThanOrEqual(decimal.Zero) {
			return VariablePaymentResult{}, errors.New("ifrs16: initial and current index must be positive")
		}
		adjusted := in.BasePayment.Mul(in.CurrentIndex).Div(in.InitialIndex).Round(2)
		return VariablePaymentResult{
			LeaseLiabilityIncluded: adjusted,
			Currency:               in.Currency,
		}, nil
	}
	usageExpense := in.UsageVolume.Mul(in.UsageRate).Round(2)
	return VariablePaymentResult{
		PeriodExpensePL: usageExpense,
		Currency:        in.Currency,
	}, nil
}

// ReassessIndexOrRate computes the lease liability and ROU asset adjustment when
// index/rate-linked payments change (IFRS 16.42(b)).
func ReassessIndexOrRate(currentLiability, revisedPV, currentROU decimal.Decimal) (newLiability, newROU, delta decimal.Decimal) {
	delta = revisedPV.Sub(currentLiability)
	newLiability = revisedPV
	newROU = currentROU.Add(delta)
	if newROU.IsNegative() {
		newROU = decimal.Zero
	}
	return newLiability, newROU, delta
}

// AssessROUImpairment measures IAS 36 impairment on a right-of-use asset (IFRS 16.33).
func AssessROUImpairment(rouCarrying, recoverableAmount decimal.Decimal) (newROU, impairmentLoss decimal.Decimal) {
	if recoverableAmount.LessThan(rouCarrying) {
		impairmentLoss = rouCarrying.Sub(recoverableAmount)
		return recoverableAmount, impairmentLoss
	}
	return rouCarrying, decimal.Zero
}

// TerminateLease computes derecognition of lease liability and ROU asset on
// full or partial termination (IFRS 16.46(a)).
func TerminateLease(liabilityCarrying, rouCarrying, terminationPenalty decimal.Decimal) (gainLoss decimal.Decimal) {
	return liabilityCarrying.Sub(rouCarrying).Sub(terminationPenalty)
}

// SetProfileConfig configures the host's IFRS 16 edition, effective date, and jurisdiction.
func (m *Module) SetProfileConfig(cfg standards.StandardProfileConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.profileConfig = cfg
}

// SetDisclosures configures a durable disclosure provider for IFRS 16.
func (m *Module) SetDisclosures(provider standards.DisclosureProvider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.disclosures = provider
}

// GetDisclosures implements standards.DisclosureProvider for IFRS 16.
func (m *Module) GetDisclosures(ctx context.Context, query reporting.DisclosureQuery) ([]reporting.StructuredDisclosure, error) {
	if m == nil {
		return nil, fmt.Errorf("IFRS 16: module is nil")
	}
	if ctx == nil {
		return nil, fmt.Errorf("IFRS 16: context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	provider := m.disclosures
	m.mu.RUnlock()
	if provider == nil {
		return []reporting.StructuredDisclosure{}, nil
	}
	return provider.GetDisclosures(ctx, query)
}
