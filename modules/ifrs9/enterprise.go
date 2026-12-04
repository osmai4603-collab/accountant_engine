package ifrs9

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

// DerecognitionKind distinguishes full derecognition, modification, and write-off (IFRS 9.3.2 / 5.4.4).
type DerecognitionKind string

const (
	DerecognitionTransfer     DerecognitionKind = "transfer"
	DerecognitionModification DerecognitionKind = "modification"
	DerecognitionWriteOff     DerecognitionKind = "write_off"
)

type TransferConclusion string

const (
	TransferFullDerecognition    TransferConclusion = "full_derecognition"
	TransferPartialDerecognition TransferConclusion = "partial_derecognition"
	TransferNoDerecognition      TransferConclusion = "no_derecognition"
)

type DerecognitionInput struct {
	EventID                 uuid.UUID
	InstrumentID            uuid.UUID
	Kind                    DerecognitionKind
	GrossCarryingAmount     decimal.Decimal
	LossAllowance           decimal.Decimal
	ConsiderationReceived   decimal.Decimal
	ModifiedPresentValue    decimal.Decimal
	SubstantialMod          bool
	SubstantialModAssessed  bool
	TransferConclusion      TransferConclusion
	DerecognizedFairValue   decimal.Decimal
	RetainedFairValue       decimal.Decimal
	Currency                string
	EffectiveDate           time.Time
	AssessmentSource        string
	HostConclusionRationale string
	HostEvidenceReference   string
}

type DerecognitionResult struct {
	EventID                 uuid.UUID
	InstrumentID            uuid.UUID
	Kind                    DerecognitionKind
	GrossCarryingAmount     decimal.Decimal
	LossAllowance           decimal.Decimal
	ConsiderationReceived   decimal.Decimal
	NetCarryingAmount       decimal.Decimal
	DerecognitionGainLoss   decimal.Decimal
	AllowanceReleased       decimal.Decimal
	AllowanceApplied        decimal.Decimal
	DerecognizedGross       decimal.Decimal
	RetainedGross           decimal.Decimal
	RetainedLossAllowance   decimal.Decimal
	ConsiderationLiability  decimal.Decimal
	NewAssetGross           decimal.Decimal
	Derecognized            bool
	Currency                string
	EffectiveDate           time.Time
	AssessmentSource        string
	HostConclusionRationale string
	HostEvidenceReference   string
}

// EvaluateDerecognition applies a host-documented full, partial, or no-transfer
// conclusion, a host-assessed modification result, or a write-off to supplied
// carrying amounts (IFRS 9.3.2, 5.4.3, and 5.4.4). It does not decide whether
// risks, rewards, control, or a modification are substantial.
func EvaluateDerecognition(in DerecognitionInput) (DerecognitionResult, error) {
	if in.EventID == uuid.Nil || in.InstrumentID == uuid.Nil || strings.TrimSpace(in.Currency) == "" || in.EffectiveDate.IsZero() {
		return DerecognitionResult{}, errors.New("ifrs9: event id, instrument id, currency, and effective date are required")
	}
	if strings.TrimSpace(in.AssessmentSource) == "" || strings.TrimSpace(in.HostConclusionRationale) == "" ||
		strings.TrimSpace(in.HostEvidenceReference) == "" {
		return DerecognitionResult{}, errors.New("ifrs9: host conclusion source, rationale, and evidence reference are required")
	}
	if _, err := types.NewMoney(decimal.Zero, in.Currency); err != nil {
		return DerecognitionResult{}, errors.New("ifrs9: invalid currency")
	}
	grossCarrying, err := roundDerecognitionAmount(in.GrossCarryingAmount, in.Currency)
	if err != nil {
		return DerecognitionResult{}, errors.New("ifrs9: invalid gross carrying amount")
	}
	lossAllowance, err := roundDerecognitionAmount(in.LossAllowance, in.Currency)
	if err != nil {
		return DerecognitionResult{}, errors.New("ifrs9: invalid loss allowance")
	}
	consideration, err := roundDerecognitionAmount(in.ConsiderationReceived, in.Currency)
	if err != nil {
		return DerecognitionResult{}, errors.New("ifrs9: invalid consideration")
	}
	modifiedPV, err := roundDerecognitionAmount(in.ModifiedPresentValue, in.Currency)
	if err != nil {
		return DerecognitionResult{}, errors.New("ifrs9: invalid modified present value")
	}
	if grossCarrying.IsNegative() || grossCarrying.IsZero() || lossAllowance.IsNegative() ||
		lossAllowance.GreaterThan(grossCarrying) || consideration.IsNegative() {
		return DerecognitionResult{}, errors.New("ifrs9: gross carrying amount must be positive, consideration and allowance non-negative, and allowance cannot exceed carrying amount")
	}
	netCarrying := grossCarrying.Sub(lossAllowance)
	result := DerecognitionResult{
		EventID: in.EventID, InstrumentID: in.InstrumentID, Kind: in.Kind,
		GrossCarryingAmount: grossCarrying, LossAllowance: lossAllowance,
		ConsiderationReceived: consideration,
		NetCarryingAmount:     netCarrying, Currency: in.Currency, EffectiveDate: in.EffectiveDate.UTC(),
		AssessmentSource:        strings.TrimSpace(in.AssessmentSource),
		HostConclusionRationale: strings.TrimSpace(in.HostConclusionRationale),
		HostEvidenceReference:   strings.TrimSpace(in.HostEvidenceReference),
	}
	switch in.Kind {
	case DerecognitionTransfer:
		switch in.TransferConclusion {
		case TransferFullDerecognition:
			result.Derecognized = true
			result.DerecognizedGross = grossCarrying
			result.AllowanceReleased = lossAllowance
		case TransferPartialDerecognition:
			if !in.DerecognizedFairValue.IsPositive() || !in.RetainedFairValue.IsPositive() {
				return DerecognitionResult{}, errors.New("ifrs9: partial transfer requires positive fair values for derecognized and retained rights")
			}
			minorUnits := int32(types.CurrencyMinorUnit(in.Currency))
			derecognizedFairValue, fvErr := roundDerecognitionAmount(in.DerecognizedFairValue, in.Currency)
			if fvErr != nil || !derecognizedFairValue.IsPositive() {
				return DerecognitionResult{}, errors.New("ifrs9: invalid fair value for derecognized rights")
			}
			retainedFairValue, fvErr := roundDerecognitionAmount(in.RetainedFairValue, in.Currency)
			if fvErr != nil || !retainedFairValue.IsPositive() {
				return DerecognitionResult{}, errors.New("ifrs9: invalid fair value for retained rights")
			}
			transferRatio := derecognizedFairValue.Div(derecognizedFairValue.Add(retainedFairValue))
			result.Derecognized = true
			result.DerecognizedGross = grossCarrying.Mul(transferRatio).RoundBank(minorUnits)
			result.AllowanceReleased = lossAllowance.Mul(transferRatio).RoundBank(minorUnits)
			result.RetainedGross = grossCarrying.Sub(result.DerecognizedGross)
			result.RetainedLossAllowance = lossAllowance.Sub(result.AllowanceReleased)
		default:
			if in.TransferConclusion != TransferNoDerecognition {
				return DerecognitionResult{}, fmt.Errorf("ifrs9: unsupported transfer conclusion %q", in.TransferConclusion)
			}
			result.RetainedGross = grossCarrying
			result.RetainedLossAllowance = lossAllowance
			result.ConsiderationLiability = consideration
		}
		if result.Derecognized {
			transferredNet := result.DerecognizedGross.Sub(result.AllowanceReleased)
			result.NetCarryingAmount = transferredNet
			result.DerecognitionGainLoss = consideration.Sub(transferredNet)
		}
		return result, nil
	case DerecognitionModification:
		if !in.SubstantialModAssessed || modifiedPV.IsNegative() {
			return DerecognitionResult{}, errors.New("ifrs9: modification requires an evidenced substantiality assessment and non-negative modified present value")
		}
		if in.SubstantialMod {
			result.Derecognized = true
			result.DerecognizedGross = grossCarrying
			result.AllowanceReleased = lossAllowance
			result.NewAssetGross = modifiedPV
			result.DerecognitionGainLoss = modifiedPV.Sub(netCarrying)
		} else {
			if lossAllowance.GreaterThan(modifiedPV) {
				return DerecognitionResult{}, errors.New("ifrs9: allowance must be remeasured before the modified asset would have a negative net carrying amount")
			}
			result.NewAssetGross = modifiedPV
			result.NetCarryingAmount = modifiedPV.Sub(lossAllowance)
			result.DerecognitionGainLoss = modifiedPV.Sub(grossCarrying)
			result.RetainedGross = modifiedPV
			result.RetainedLossAllowance = lossAllowance
		}
		return result, nil
	case DerecognitionWriteOff:
		result.DerecognitionGainLoss = netCarrying.Neg()
		result.AllowanceApplied = lossAllowance
		result.DerecognizedGross = grossCarrying
		result.Derecognized = true
		return result, nil
	default:
		return DerecognitionResult{}, fmt.Errorf("ifrs9: unsupported derecognition kind %q", in.Kind)
	}
}

type DerecognitionAccounts struct {
	FinancialAssetAccountID     uuid.UUID
	LossAllowanceAccountID      uuid.UUID
	ConsiderationAccountID      uuid.UUID
	FinancialLiabilityAccountID uuid.UUID
	GainAccountID               uuid.UUID
	LossAccountID               uuid.UUID
}

// BuildDerecognitionJournal builds a balanced, replay-stable draft. EventID is
// used as the journal entry ID; the application must still enforce the matching
// instrument/event idempotency key when posting.
func BuildDerecognitionJournal(
	in DerecognitionInput,
	journalID uuid.UUID,
	accounts DerecognitionAccounts,
) (journal.JournalEntry, error) {
	result, err := EvaluateDerecognition(in)
	if err != nil {
		return journal.JournalEntry{}, err
	}
	if journalID == uuid.Nil {
		return journal.JournalEntry{}, errors.New("ifrs9: journal ID is required")
	}
	currency := in.Currency
	lines := make([]journal.EntryLine, 0, 5)
	appendDebit := func(account uuid.UUID, amount decimal.Decimal) error {
		if amount.IsZero() {
			return nil
		}
		if account == uuid.Nil {
			return ErrMeasurementAccounts
		}
		money, moneyErr := derecognitionMoney(amount, currency)
		if moneyErr != nil {
			return moneyErr
		}
		lines = append(lines, debitLine(account, money, nil))
		return nil
	}
	appendCredit := func(account uuid.UUID, amount decimal.Decimal) error {
		if amount.IsZero() {
			return nil
		}
		if account == uuid.Nil {
			return ErrMeasurementAccounts
		}
		money, moneyErr := derecognitionMoney(amount, currency)
		if moneyErr != nil {
			return moneyErr
		}
		lines = append(lines, creditLine(account, money, nil))
		return nil
	}
	appendGainLoss := func(amount decimal.Decimal) error {
		if amount.IsPositive() {
			return appendCredit(accounts.GainAccountID, amount)
		}
		if amount.IsNegative() {
			return appendDebit(accounts.LossAccountID, amount.Abs())
		}
		return nil
	}

	switch in.Kind {
	case DerecognitionTransfer:
		if result.Derecognized {
			if err := appendDebit(accounts.ConsiderationAccountID, result.ConsiderationReceived); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendDebit(accounts.LossAllowanceAccountID, result.AllowanceReleased); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendCredit(accounts.FinancialAssetAccountID, result.DerecognizedGross); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendGainLoss(result.DerecognitionGainLoss); err != nil {
				return journal.JournalEntry{}, err
			}
		} else {
			if err := appendDebit(accounts.ConsiderationAccountID, result.ConsiderationReceived); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendCredit(accounts.FinancialLiabilityAccountID, result.ConsiderationLiability); err != nil {
				return journal.JournalEntry{}, err
			}
		}
	case DerecognitionModification:
		if result.Derecognized {
			if err := appendDebit(accounts.FinancialAssetAccountID, result.NewAssetGross); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendDebit(accounts.LossAllowanceAccountID, result.AllowanceReleased); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendCredit(accounts.FinancialAssetAccountID, result.DerecognizedGross); err != nil {
				return journal.JournalEntry{}, err
			}
			if err := appendGainLoss(result.DerecognitionGainLoss); err != nil {
				return journal.JournalEntry{}, err
			}
		} else {
			adjustment := result.NewAssetGross.Sub(result.GrossCarryingAmount)
			if adjustment.IsPositive() {
				if err := appendDebit(accounts.FinancialAssetAccountID, adjustment); err != nil {
					return journal.JournalEntry{}, err
				}
				if err := appendGainLoss(adjustment); err != nil {
					return journal.JournalEntry{}, err
				}
			} else if adjustment.IsNegative() {
				if err := appendDebit(accounts.LossAccountID, adjustment.Abs()); err != nil {
					return journal.JournalEntry{}, err
				}
				if err := appendCredit(accounts.FinancialAssetAccountID, adjustment.Abs()); err != nil {
					return journal.JournalEntry{}, err
				}
			}
		}
	case DerecognitionWriteOff:
		if err := appendDebit(accounts.LossAllowanceAccountID, result.AllowanceApplied); err != nil {
			return journal.JournalEntry{}, err
		}
		if err := appendDebit(accounts.LossAccountID, result.DerecognitionGainLoss.Abs()); err != nil {
			return journal.JournalEntry{}, err
		}
		if err := appendCredit(accounts.FinancialAssetAccountID, result.DerecognizedGross); err != nil {
			return journal.JournalEntry{}, err
		}
	}
	entry, err := newJournalEntry(journalID, in.EffectiveDate,
		"ifrs9-"+string(in.Kind)+":"+in.InstrumentID.String(), lines)
	if err != nil {
		return journal.JournalEntry{}, err
	}
	entry.ID = types.JournalEntryID(in.EventID)
	entry.SourceModule = "ifrs9"
	entry.ReferenceID = in.EventID.String()
	return entry, nil
}

func derecognitionMoney(amount decimal.Decimal, currency string) (types.Money, error) {
	return types.NewMoney(amount.RoundBank(int32(types.CurrencyMinorUnit(currency))), currency)
}

func roundDerecognitionAmount(amount decimal.Decimal, currency string) (decimal.Decimal, error) {
	money, err := types.NewMoney(amount, currency)
	if err != nil {
		return decimal.Zero, err
	}
	return money.Amount(), nil
}

type HedgeType string

const (
	HedgeFairValue HedgeType = "fair_value"
	HedgeCashFlow  HedgeType = "cash_flow"
)

type HedgeInput struct {
	RelationshipID                    uuid.UUID
	HedgingInstrumentID               uuid.UUID
	HedgedItemID                      uuid.UUID
	Type                              HedgeType
	HedgingInstrumentGain             decimal.Decimal
	HedgedItemGain                    decimal.Decimal
	Currency                          string
	EffectiveDate                     time.Time
	DocumentationRef                  string
	AssessmentSource                  string
	AssessmentReference               string
	RiskManagementObjective           string
	HedgeRatio                        decimal.Decimal
	EconomicRelationshipExists        bool
	CreditRiskNotDominant             bool
	PolicyPermitsDollarOffset         bool
	HedgedItemIsForecastTransaction   bool
	ForecastTransactionHighlyProbable bool
}

type HedgeResult struct {
	RelationshipID      uuid.UUID
	HedgingInstrumentID uuid.UUID
	HedgedItemID        uuid.UUID
	Type                HedgeType
	EffectivePortionOCI decimal.Decimal
	IneffectivenessPL   decimal.Decimal
	FairValueAdjPL      decimal.Decimal
	Effective           bool
	Currency            string
	EffectiveDate       time.Time
	DocumentationRef    string
	AssessmentSource    string
	AssessmentReference string
}

var (
	ErrHedgeDesignationInvalid = errors.New("ifrs9: hedge designation is incomplete or does not meet host-confirmed qualifying conditions")
	ErrHedgeOffsetDirection    = errors.New("ifrs9: hedged-item and hedging-instrument changes do not offset")
)

// EvaluateHedgeEffectiveness measures IFRS 9 Chapter 6 hedge accounting outcomes
// (fair-value hedge P&L offset and cash-flow hedge OCI/ineffectiveness split).
func EvaluateHedgeEffectiveness(in HedgeInput) (HedgeResult, error) {
	if in.RelationshipID == uuid.Nil || in.HedgingInstrumentID == uuid.Nil || in.HedgedItemID == uuid.Nil ||
		in.HedgingInstrumentID == in.HedgedItemID || strings.TrimSpace(in.Currency) == "" || in.EffectiveDate.IsZero() ||
		strings.TrimSpace(in.DocumentationRef) == "" || strings.TrimSpace(in.AssessmentSource) == "" ||
		strings.TrimSpace(in.AssessmentReference) == "" || strings.TrimSpace(in.RiskManagementObjective) == "" ||
		!in.HedgeRatio.IsPositive() || !in.EconomicRelationshipExists || !in.CreditRiskNotDominant ||
		!in.PolicyPermitsDollarOffset ||
		(in.HedgedItemIsForecastTransaction && !in.ForecastTransactionHighlyProbable) {
		return HedgeResult{}, ErrHedgeDesignationInvalid
	}
	if in.HedgingInstrumentGain.IsPositive() && in.HedgedItemGain.IsPositive() ||
		in.HedgingInstrumentGain.IsNegative() && in.HedgedItemGain.IsNegative() {
		return HedgeResult{}, ErrHedgeOffsetDirection
	}
	result := HedgeResult{
		RelationshipID: in.RelationshipID, HedgingInstrumentID: in.HedgingInstrumentID,
		HedgedItemID: in.HedgedItemID, Type: in.Type, Effective: true,
		Currency: in.Currency, EffectiveDate: in.EffectiveDate.UTC(),
		DocumentationRef:    strings.TrimSpace(in.DocumentationRef),
		AssessmentSource:    strings.TrimSpace(in.AssessmentSource),
		AssessmentReference: strings.TrimSpace(in.AssessmentReference),
	}
	switch in.Type {
	case HedgeFairValue:
		netPL := in.HedgingInstrumentGain.Add(in.HedgedItemGain)
		result.FairValueAdjPL = in.HedgedItemGain
		result.IneffectivenessPL = netPL
		return result, nil
	case HedgeCashFlow:
		// Lower of cumulative gain/loss on hedging instrument and hedged item goes to OCI; excess is ineffectiveness in P&L.
		absInst := in.HedgingInstrumentGain.Abs()
		absItem := in.HedgedItemGain.Abs()
		effective := in.HedgingInstrumentGain
		if absItem.LessThan(absInst) {
			if in.HedgingInstrumentGain.IsNegative() {
				effective = absItem.Neg()
			} else {
				effective = absItem
			}
		}
		ineffective := in.HedgingInstrumentGain.Sub(effective)
		result.EffectivePortionOCI = effective
		result.IneffectivenessPL = ineffective
		return result, nil
	default:
		return HedgeResult{}, fmt.Errorf("ifrs9: unsupported hedge type %q", in.Type)
	}
}

type ModelGovernanceInput struct {
	ModelVersion          string
	SPPIAssessmentRef     string
	BusinessModelRef      string
	IndependentReviewerID string
	ReviewerIsIndependent bool
	ValidationReportRef   string
	ValidationReportHash  string
	ApprovalReference     string
	Approved              bool
	ValidatedAt           time.Time
	ReviewExpiresAt       time.Time
}

// ValidateModelGovernance enforces independent validation and host-responsibility
// boundaries (SPPI & business-model classification) before model activation.
func ValidateModelGovernance(in ModelGovernanceInput) error {
	if strings.TrimSpace(in.ModelVersion) == "" ||
		strings.TrimSpace(in.SPPIAssessmentRef) == "" ||
		strings.TrimSpace(in.BusinessModelRef) == "" ||
		strings.TrimSpace(in.IndependentReviewerID) == "" ||
		!in.ReviewerIsIndependent ||
		strings.TrimSpace(in.ValidationReportRef) == "" ||
		!validSHA256SourceHash(in.ValidationReportHash) ||
		strings.TrimSpace(in.ApprovalReference) == "" || !in.Approved ||
		in.ValidatedAt.IsZero() || in.ReviewExpiresAt.IsZero() || !in.ReviewExpiresAt.After(in.ValidatedAt) {
		return errors.New("ifrs9: model governance requires independent reviewer, hashed validation report, explicit approval, validation date, and future expiry")
	}
	return nil
}

// ValidateModelGovernanceAt gates use of an approved model on the reporting
// date and requires reassessment after the approved validation expires.
func ValidateModelGovernanceAt(in ModelGovernanceInput, asOf time.Time) error {
	if asOf.IsZero() || ValidateModelGovernance(in) != nil ||
		in.ValidatedAt.After(asOf) || in.ReviewExpiresAt.Before(asOf) {
		return errors.New("ifrs9: model validation is not current for the requested date")
	}
	return nil
}

// SetProfileConfig configures the host's IFRS 9 edition, effective date, and jurisdiction.
func (m *Module) SetProfileConfig(cfg standards.StandardProfileConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.profileConfig = cfg
}
