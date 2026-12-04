package ifrs15

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
)

var (
	ErrRevenueMappingRequired                  = errors.New("IFRS 15 journal mapping is required")
	ErrRevenueApplicationRequired              = errors.New("IFRS 15 posting application is required")
	ErrRevenueEvidenceRequired                 = errors.New("external service-delivery evidence is required")
	ErrRevenueEventConflict                    = errors.New("revenue event ID was reused with different inputs")
	ErrRevenueAssessmentRequired               = errors.New("IFRS 15 contract assessment is incomplete or unsupported")
	ErrVariableFinancingCombinationUnsupported = errors.New("combined variable consideration and significant financing is not supported")
)

// FiveStepAssessment contains host-assessed contract facts. The engine validates
// their presence; it does not make legal, credit, or control-transfer judgments.
type FiveStepAssessment struct {
	ContractID                  uuid.UUID
	CustomerID                  uuid.UUID
	AssessmentSource            string
	AssessmentEvidenceReference string
	AssessmentEffectiveDate     time.Time
	Approved                    bool
	EnforceableRightsIdentified bool
	PaymentTermsIdentified      bool
	CommercialSubstance         bool
	CollectibilityProbable      bool
	FixedTransactionPrice       bool
	HasVariableConsideration    bool
	HasSignificantFinancing     bool
	DistinctObligationIDs       []uuid.UUID
	TransactionPrice            types.Money
	Obligations                 []PerformanceObligation

	// Extended P11-01 assessments:
	VariableEstimate   *VariableConsiderationEstimate
	FinancingComponent *FinancingComponent
}

// NewAssessedContract validates the supported five-step inputs, then applies
// relative standalone-selling-price allocation. Supports fixed transaction price,
// variable consideration (IFRS 15.56-58), and significant financing (IFRS 15.60-65).
func NewAssessedContract(input FiveStepAssessment) (Contract, error) {
	if input.ContractID == uuid.Nil || input.CustomerID == uuid.Nil ||
		strings.TrimSpace(input.AssessmentSource) == "" ||
		strings.TrimSpace(input.AssessmentEvidenceReference) == "" ||
		input.AssessmentEffectiveDate.IsZero() ||
		!input.Approved || !input.EnforceableRightsIdentified ||
		!input.PaymentTermsIdentified || !input.CommercialSubstance ||
		!input.CollectibilityProbable {
		return Contract{}, ErrRevenueAssessmentRequired
	}
	if !input.FixedTransactionPrice && !input.HasVariableConsideration {
		return Contract{}, ErrRevenueAssessmentRequired
	}
	if input.HasVariableConsideration {
		if input.VariableEstimate == nil || input.VariableEstimate.FinalAmount.Currency() == "" {
			return Contract{}, ErrRevenueAssessmentRequired
		}
		estimate := cloneVariableEstimate(*input.VariableEstimate)
		if estimate.Source == "" {
			estimate.Source = strings.TrimSpace(input.AssessmentSource)
		}
		if estimate.EvidenceReference == "" {
			estimate.EvidenceReference = strings.TrimSpace(input.AssessmentEvidenceReference)
		}
		if estimate.ReassessmentTrigger == "" {
			estimate.ReassessmentTrigger = "contract_inception"
		}
		if estimate.AsOfDate.IsZero() {
			estimate.AsOfDate = input.AssessmentEffectiveDate
		}
		if err := estimate.validateForAssessment(); err != nil {
			return Contract{}, ErrRevenueAssessmentRequired
		}
		input.VariableEstimate = &estimate
	} else if input.VariableEstimate != nil {
		return Contract{}, ErrRevenueAssessmentRequired
	}
	if input.HasVariableConsideration && input.HasSignificantFinancing {
		return Contract{}, ErrVariableFinancingCombinationUnsupported
	}
	if input.HasSignificantFinancing {
		if input.FinancingComponent == nil {
			return Contract{}, ErrRevenueAssessmentRequired
		}
	} else if input.FinancingComponent != nil {
		return Contract{}, ErrRevenueAssessmentRequired
	}
	if len(input.DistinctObligationIDs) != len(input.Obligations) || len(input.Obligations) == 0 {
		return Contract{}, fmt.Errorf("%w: all performance obligations must be host-assessed as distinct", ErrRevenueAssessmentRequired)
	}
	distinct := make(map[uuid.UUID]struct{}, len(input.DistinctObligationIDs))
	for _, id := range input.DistinctObligationIDs {
		if id == uuid.Nil {
			return Contract{}, ErrRevenueAssessmentRequired
		}
		if _, exists := distinct[id]; exists {
			return Contract{}, fmt.Errorf("%w: duplicate distinct-obligation assessment", ErrRevenueAssessmentRequired)
		}
		distinct[id] = struct{}{}
	}
	for _, obligation := range input.Obligations {
		if _, ok := distinct[obligation.ID]; !ok {
			return Contract{}, fmt.Errorf("%w: obligation %s has no distinct assessment", ErrRevenueAssessmentRequired, obligation.ID)
		}
		delete(distinct, obligation.ID)
	}
	if len(distinct) != 0 {
		return Contract{}, ErrRevenueAssessmentRequired
	}

	var initialFinancing *FinancingComponent
	if input.HasSignificantFinancing {
		component := *input.FinancingComponent
		if component.ContractID != input.ContractID ||
			component.NominalAmount.Currency() != input.TransactionPrice.Currency() ||
			!component.NominalAmount.Equal(input.TransactionPrice) {
			return Contract{}, fmt.Errorf("%w: financing calculation must match the assessed contract and nominal consideration", ErrRevenueAssessmentRequired)
		}
		if component.RateSource == "" {
			component.RateSource = strings.TrimSpace(input.AssessmentSource)
		}
		if component.RateEvidenceReference == "" {
			component.RateEvidenceReference = strings.TrimSpace(input.AssessmentEvidenceReference)
		}
		if err := component.validateForContract(input.ContractID, input.TransactionPrice.Currency()); err != nil {
			return Contract{}, fmt.Errorf("%w: %v", ErrRevenueAssessmentRequired, err)
		}
		component.Schedule = append([]FinancingSchedulePeriod(nil), component.Schedule...)
		initialFinancing = &component
	}

	effectivePrice := input.TransactionPrice
	if input.HasVariableConsideration && input.VariableEstimate != nil {
		if input.FixedTransactionPrice && input.TransactionPrice.Amount().IsPositive() {
			var err error
			effectivePrice, err = input.TransactionPrice.Add(input.VariableEstimate.FinalAmount)
			if err != nil {
				return Contract{}, err
			}
		} else {
			effectivePrice = input.VariableEstimate.FinalAmount
		}
	}
	if initialFinancing != nil {
		effectivePrice = initialFinancing.TransactionPrice
	}

	contract, err := NewContract(input.ContractID, input.CustomerID, effectivePrice, input.Obligations)
	if err != nil {
		return Contract{}, err
	}
	contract.Assessment = &ContractAssessmentProvenance{
		Source:            strings.TrimSpace(input.AssessmentSource),
		EvidenceReference: strings.TrimSpace(input.AssessmentEvidenceReference),
		EffectiveDate:     input.AssessmentEffectiveDate,
	}
	contract.InitialFinancingComponent = initialFinancing
	if input.HasVariableConsideration && input.VariableEstimate != nil {
		zero, zeroErr := types.Zero(contract.Currency)
		if zeroErr != nil {
			return Contract{}, zeroErr
		}
		estimate := cloneVariableEstimate(*input.VariableEstimate)
		estimate.PreviousFinalAmount = nil
		estimate.ChangeFromPrevious = zero
		contract.VariableConsiderationHistory = []VariableConsiderationEstimate{estimate}
	}
	if err := contract.Validate(); err != nil {
		return Contract{}, fmt.Errorf("%w: %v", ErrRevenueAssessmentRequired, err)
	}
	return contract, nil
}

// RevenueJournalMapping binds the workflow to real ledger identifiers.
type RevenueJournalMapping struct {
	CompanyID                uuid.UUID
	JournalID                uuid.UUID
	RevenueAccountID         uuid.UUID
	ContractAssetAccountID   uuid.UUID
	ContractLiabilityAccount uuid.UUID
}

func (m RevenueJournalMapping) Validate() error {
	if m.CompanyID == uuid.Nil || m.JournalID == uuid.Nil ||
		m.RevenueAccountID == uuid.Nil || m.ContractAssetAccountID == uuid.Nil ||
		m.ContractLiabilityAccount == uuid.Nil ||
		m.RevenueAccountID == m.ContractAssetAccountID ||
		m.RevenueAccountID == m.ContractLiabilityAccount ||
		m.ContractAssetAccountID == m.ContractLiabilityAccount {
		return ErrRevenueMappingRequired
	}
	return nil
}

// RevenuePostingApplication is an application-layer posting capability. Its
// implementation must honor idempotencyKey: replaying the same key and entry
// must return success for the original posting, while a changed payload must fail.
// The module adapter implements it with standards.StandardPostingCapability.
type RevenuePostingApplication interface {
	PostRevenueEntry(ctx context.Context, entry journal.JournalEntry, idempotencyKey string) error
}

// ServiceDeliveryEvidence is supplied by the host; IFRS 15 does not infer that
// delivery, acceptance, or progress occurred from dates or schedules.
type ServiceDeliveryEvidence struct {
	Satisfied         bool
	MeasureBasis      string
	Source            string
	EvidenceReference string
}

// SatisfactionEvent is a host-measured amount for one performance obligation.
type SatisfactionEvent struct {
	ID           uuid.UUID
	ObligationID uuid.UUID
	Amount       types.Money
	Date         time.Time
	Evidence     ServiceDeliveryEvidence
}

type pendingRecognition struct {
	hash  string
	entry journal.JournalEntry
}

type postedRecognition struct {
	hash     string
	contract Contract
	entry    journal.JournalEntry
}

// WorkflowOption configures optional RevenueWorkflow features like durable storage.
type WorkflowOption func(*RevenueWorkflow)

// WithWorkflowContractStore binds a durable ContractStore to the revenue workflow.
func WithWorkflowContractStore(store ContractStore) WorkflowOption {
	return func(w *RevenueWorkflow) {
		if store != nil {
			w.store = store
		}
	}
}

// RevenueWorkflow performs only measured recognition and commits durable
// contract state after the configured application confirms successful posting.
type RevenueWorkflow struct {
	mapping RevenueJournalMapping
	app     RevenuePostingApplication
	store   ContractStore

	mu             sync.RWMutex
	contracts      map[uuid.UUID]Contract
	recognizedByPO map[uuid.UUID]map[uuid.UUID]types.Money
	pending        map[string]pendingRecognition
	posted         map[string]postedRecognition
}

func NewRevenueWorkflow(mapping RevenueJournalMapping, app RevenuePostingApplication, opts ...WorkflowOption) (*RevenueWorkflow, error) {
	if err := mapping.Validate(); err != nil {
		return nil, err
	}
	if app == nil {
		return nil, ErrRevenueApplicationRequired
	}
	w := &RevenueWorkflow{
		mapping:        mapping,
		app:            app,
		store:          NewInMemoryContractStore(),
		contracts:      make(map[uuid.UUID]Contract),
		recognizedByPO: make(map[uuid.UUID]map[uuid.UUID]types.Money),
		pending:        make(map[string]pendingRecognition),
		posted:         make(map[string]postedRecognition),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}

	// Recover existing contracts from durable store if available
	if w.store != nil {
		existing, err := w.store.ListContracts(context.Background(), w.mapping.CompanyID)
		if err != nil {
			return nil, fmt.Errorf("recover IFRS 15 contracts: %w", err)
		}
		for _, c := range existing {
			w.contracts[c.ID] = cloneContract(c)
			recMap := make(map[uuid.UUID]types.Money, len(c.Obligations))
			zero, _ := types.Zero(c.Currency)
			for _, obl := range c.Obligations {
				if c.RecognizedPrices != nil {
					if amt, ok := c.RecognizedPrices[obl.ID]; ok {
						recMap[obl.ID] = amt
						continue
					}
				}
				recMap[obl.ID] = zero
			}
			w.recognizedByPO[c.ID] = recMap
			for _, receipt := range c.RecognitionEventHistory {
				key := c.ID.String() + ":" + receipt.EventID.String()
				w.posted[key] = postedRecognition{
					hash: receipt.PayloadHash, contract: cloneContract(c), entry: receipt.Entry.Clone(),
				}
			}
		}
	}

	return w, nil
}

func (w *RevenueWorkflow) AddContract(input FiveStepAssessment) (Contract, error) {
	if w == nil {
		return Contract{}, ErrInvalidContract
	}
	contract, err := NewAssessedContract(input)
	if err != nil {
		return Contract{}, err
	}
	if !contract.RecognizedAmount.Amount().IsZero() {
		return Contract{}, ErrInvalidContract
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.contracts[contract.ID]; exists {
		return Contract{}, ErrInvalidContract
	}
	contract = cloneContract(contract)
	zero, err := types.Zero(contract.Currency)
	if err != nil {
		return Contract{}, err
	}
	recognized := make(map[uuid.UUID]types.Money, len(contract.Obligations))
	for _, obligation := range contract.Obligations {
		recognized[obligation.ID] = zero
	}
	if w.store != nil {
		if err := w.store.SaveContract(context.Background(), w.mapping.CompanyID, contract); err != nil {
			return Contract{}, fmt.Errorf("persist IFRS 15 contract: %w", err)
		}
	}
	w.contracts[contract.ID] = contract
	w.recognizedByPO[contract.ID] = recognized

	return cloneContract(contract), nil
}

func (w *RevenueWorkflow) Contract(id uuid.UUID) (Contract, bool) {
	if w == nil {
		return Contract{}, false
	}
	w.mu.RLock()
	contract, ok := w.contracts[id]
	w.mu.RUnlock()
	if ok {
		return cloneContract(contract), true
	}
	if w.store != nil {
		stored, err := w.store.GetContract(context.Background(), w.mapping.CompanyID, id)
		if err == nil {
			w.mu.Lock()
			w.contracts[id] = cloneContract(stored)
			w.mu.Unlock()
			return stored, true
		}
	}
	return Contract{}, false
}

// Recognize posts the amount measured by the host and commits contract state
// only after posting succeeds. Event IDs are idempotency keys; a retry after an
// uncertain posting response reuses the exact journal draft and key.
func (w *RevenueWorkflow) Recognize(
	ctx context.Context,
	contractID uuid.UUID,
	event SatisfactionEvent,
) (Contract, journal.JournalEntry, error) {
	if w == nil {
		return Contract{}, journal.JournalEntry{}, ErrInvalidContract
	}
	if err := ctx.Err(); err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if event.ID == uuid.Nil || event.ObligationID == uuid.Nil || event.Date.IsZero() ||
		event.Amount.Currency() == "" || !event.Amount.Amount().IsPositive() ||
		!event.Evidence.Satisfied || strings.TrimSpace(event.Evidence.MeasureBasis) == "" ||
		strings.TrimSpace(event.Evidence.Source) == "" ||
		strings.TrimSpace(event.Evidence.EvidenceReference) == "" {
		return Contract{}, journal.JournalEntry{}, ErrRevenueEvidenceRequired
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	contract, ok := w.contracts[contractID]
	if !ok {
		return Contract{}, journal.JournalEntry{}, ErrContractNotFound
	}
	key := contractID.String() + ":" + event.ID.String()
	hash, err := satisfactionHash(contractID, event)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if result, exists := w.posted[key]; exists {
		if result.hash != hash {
			return Contract{}, journal.JournalEntry{}, ErrRevenueEventConflict
		}
		return cloneContract(result.contract), result.entry.Clone(), nil
	}
	pending, hasPending := w.pending[key]
	if hasPending && pending.hash != hash {
		return Contract{}, journal.JournalEntry{}, ErrRevenueEventConflict
	}
	allocated, exists := contract.AllocatedPrices[event.ObligationID]
	if !exists {
		return Contract{}, journal.JournalEntry{}, ErrObligationNotFound
	}
	if event.Amount.Currency() != contract.Currency {
		return Contract{}, journal.JournalEntry{}, ErrInvalidAmount
	}
	nextPOAmount, err := w.recognizedByPO[contractID][event.ObligationID].Add(event.Amount)
	if err != nil || nextPOAmount.GreaterThan(allocated) {
		return Contract{}, journal.JournalEntry{}, ErrRecognitionExceeded
	}
	updated, err := contract.ApplyRecognition(event.Amount)
	if err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}
	if !hasPending {
		entry, buildErr := BuildRecognitionJournal(
			contract, event.Amount, w.mapping.JournalID, event.Date,
			w.mapping.RevenueAccountID, w.mapping.ContractLiabilityAccount,
			w.mapping.ContractAssetAccountID,
		)
		if buildErr != nil {
			return Contract{}, journal.JournalEntry{}, buildErr
		}
		entry.SourceModule = "ifrs15"
		// ReferenceID is the posting request EntityID (the source document/event).
		entry.ReferenceID = event.ID.String()
		entry.Description = "IFRS 15 revenue recognition: " + entry.ReferenceID
		entry.ID = types.JournalEntryID(uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)))
		partner := partnerReference(contract.CustomerID)
		for i := range entry.Lines {
			entry.Lines[i].PartnerID = partner
		}
		if entry.CompanyID == (types.CompanyID{}) {
			entry.CompanyID = types.CompanyID(w.mapping.CompanyID)
		}
		pending = pendingRecognition{hash: hash, entry: entry}
		w.pending[key] = pending
	}
	if err := w.app.PostRevenueEntry(ctx, pending.entry, key); err != nil {
		return Contract{}, journal.JournalEntry{}, err
	}

	if updated.RecognizedPrices == nil {
		updated.RecognizedPrices = make(map[uuid.UUID]types.Money, len(updated.Obligations))
	}
	updated.RecognizedPrices[event.ObligationID] = nextPOAmount
	if updated.RecognizedAmount.Equal(updated.TransactionPrice) {
		updated.Status = ContractStatusSatisfied
	}
	updated.RecognitionEventHistory = append(updated.RecognitionEventHistory, RecognitionEventRecord{
		EventID: event.ID, PayloadHash: hash, Entry: pending.entry.Clone(),
	})

	if w.store != nil {
		if err := w.store.SaveContract(ctx, w.mapping.CompanyID, updated); err != nil {
			// Keep the pending event so a retry resubmits the same entry and
			// idempotency key to the posting application before trying persistence again.
			return Contract{}, journal.JournalEntry{}, fmt.Errorf("persist recognized IFRS 15 contract: %w", err)
		}
	}
	w.contracts[contractID] = cloneContract(updated)
	w.recognizedByPO[contractID][event.ObligationID] = nextPOAmount
	w.posted[key] = postedRecognition{hash: hash, contract: cloneContract(updated), entry: pending.entry}
	delete(w.pending, key)

	return cloneContract(updated), pending.entry.Clone(), nil
}

func satisfactionHash(contractID uuid.UUID, event SatisfactionEvent) (string, error) {
	payload := struct {
		ContractID        string `json:"contract_id"`
		EventID           string `json:"event_id"`
		ObligationID      string `json:"obligation_id"`
		Amount            string `json:"amount"`
		Currency          string `json:"currency"`
		Date              string `json:"date"`
		Satisfied         bool   `json:"satisfied"`
		MeasureBasis      string `json:"measure_basis"`
		EvidenceSource    string `json:"evidence_source"`
		EvidenceReference string `json:"evidence_reference"`
	}{
		ContractID: contractID.String(), EventID: event.ID.String(),
		ObligationID: event.ObligationID.String(), Amount: event.Amount.Amount().String(),
		Currency: event.Amount.Currency(), Date: event.Date.UTC().Format(time.RFC3339Nano),
		Satisfied:         event.Evidence.Satisfied,
		MeasureBasis:      strings.TrimSpace(event.Evidence.MeasureBasis),
		EvidenceSource:    strings.TrimSpace(event.Evidence.Source),
		EvidenceReference: strings.TrimSpace(event.Evidence.EvidenceReference),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
