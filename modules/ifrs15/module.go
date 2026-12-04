package ifrs15

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
)

type Module struct {
	mu            sync.RWMutex
	ports         standards.ModulePorts
	store         ContractStore
	profileConfig standards.StandardProfileConfig
}

type Option func(*Module)

// WithContractStore configures the module with a persistent or custom ContractStore.
func WithContractStore(store ContractStore) Option {
	return func(m *Module) {
		m.store = store
	}
}

// NewModule creates an IFRS 15 StandardModule instance.
func NewModule(opts ...Option) *Module {
	m := &Module{
		store: NewInMemoryContractStore(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}
	return m
}

var (
	_ standards.StandardModule     = (*Module)(nil)
	_ standards.DescribedModule    = (*Module)(nil)
	_ standards.DisclosureProvider = (*Module)(nil)
)

func (m *Module) Descriptor() standards.ModuleDescriptor {
	m.mu.RLock()
	cfg := m.profileConfig
	m.mu.RUnlock()
	profile := &standards.StandardProfile{
		Standard:      "IFRS 15",
		Edition:       "Not configured; host must select the applicable issued edition",
		Amendments:    []string{"Not configured; host must select applicable amendments"},
		EffectiveDate: "Not configured; host must supply the applicable effective date",
		Jurisdiction:  "Not configured; host must identify its reporting jurisdiction",
		Scope:         "Limited: supported host-assessed contracts with distinct performance obligations, relative standalone selling-price allocation, selected variable-consideration and financing calculations, three-way modification calculations, evidenced IP license assessment histories, application-backed posting, and structured disclosure payloads. Host judgments, selected contract patterns, production persistence, and professional review remain outside this module's verified scope.",
		SupportedRequirements: []standards.StandardRequirement{
			{ID: "IFRS15-5STEP-01", Summary: "Validate host-supplied five-step inputs and preserve the assessment source, evidence reference, and effective date for a supported distinct-obligation contract.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/workflow.go:NewAssessedContract", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestAssessedContractValidatesFiveStepInputs"},
			{ID: "IFRS15-ALLOC-01", Summary: "Allocate transaction price using relative standalone selling prices.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/revenue.go:NewContract", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestRelativeSSPWeightedAllocation"},
			{ID: "IFRS15-SCHEDULE-01", Summary: "Build daily or monthly recognition schedules for point-in-time and over-time obligations.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/schedule.go:BuildRecognitionSchedule", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestDailyAndMonthlyRecognitionSchedules"},
			{ID: "IFRS15-POST-01", Summary: "Post externally measured satisfaction events through a configured application posting capability, persist event idempotency receipts, and confirm contract state only after durable storage succeeds.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/workflow.go:RevenueWorkflow.Recognize", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestDurableWorkflowRecoveryAcrossRestart"},
			{ID: "IFRS15-VARIABLE-CONSIDERATION", Summary: "Estimate and constrain variable consideration using Expected Value or Most Likely Amount; retain dated, evidenced reassessments, prior estimate, movement, and rounding adjustment.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/variable.go:EstimateVariableConsideration", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestVariableConsiderationConstraining"},
			{ID: "IFRS15-FINANCING", Summary: "Calculate a supported financing component using the recorded rate, source, evidence reference, currency, and transfer/payment dates; combined variable consideration is currently rejected.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/financing.go:CalculateFinancingComponent", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestFinancingComponentCustomerFinancingAdvancePayment"},
			{ID: "IFRS15-CONTRACT-MODIFICATION", Summary: "Three-way contract modification handling under IFRS 15.18-21, including guarded reversal for prospective and cumulative catch-up changes.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/modification.go:ReverseLatestContractModification", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestContractModificationTypeBProspective,TestContractModificationTypeCCumulativeCatchUp"},
			{ID: "IFRS15-DURABLE-WORKFLOW", Summary: "Contract workflow state, durable event receipts, and lifecycle statuses through ContractStore; an in-memory test adapter and tenant-scoped PostgreSQL adapter are included.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/postgresstore/store.go:ContractStore", TestEvidence: "modules/ifrs15/postgresstore/store_test.go:TestPostgresContractStoreRoundTripAndSoftDelete"},
			{ID: "IFRS15-DISCLOSURE", Summary: "Structured financial statement disclosures under IFRS 15.113-128 (revenue disaggregation, contract balances, remaining performance obligations).", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/disclosures.go:Module.GetDisclosures", TestEvidence: "modules/ifrs15/ifrs15_test.go:TestModuleDisclosureProvider"},
			{ID: "IFRS15-PRINCIPAL-VS-AGENT", Summary: "Apply the host-determined principal/agent conclusion using dated assessment rationale and evidence for each IFRS 15.B34-B38 indicator.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/enterprise.go:EvaluatePrincipalVsAgent", TestEvidence: "modules/ifrs15/enterprise_test.go:TestPrincipalAgentHostAssessmentRetainsConflictingIndicators"},
			{ID: "IFRS15-IP-LICENSING-COMPLEX", Summary: "Recognize an evidenced right-to-use or right-to-access fee and sales-based royalties only from dated performance and sales evidence under IFRS 15.B52-B63.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/enterprise.go:EvaluateIPLicense", TestEvidence: "modules/ifrs15/enterprise_test.go:TestIFRS15EnterpriseCapabilities"},
			{ID: "IFRS15-IP-LICENSE-LIFECYCLE", Summary: "Retain dated IP license assessments, period reassessment movements, and evidenced cancellation state without making the host's legal judgment or posting adjustment.", Status: standards.RequirementLimited, Implementation: "modules/ifrs15/license_lifecycle.go:IPLicenseLifecycle", TestEvidence: "modules/ifrs15/enterprise_test.go:TestIPLicenseLifecycleCancellationAndReassessment"},
		},
		Exclusions: []string{
			"Service delivery, control transfer, acceptance, and progress measurement are supplied and evidenced by the host via ControlTransferInput; the engine does not determine them.",
			"A single assessment combining variable consideration with a significant financing component is rejected pending an explicit combined-measurement contract.",
			"The host remains responsible for principal/agent and IP-license classification judgments; the host must persist IP license lifecycle records and post any adjustment produced by reassessment or cancellation.",
			"Applying database migrations, backup/restore, security setup, performance qualification, and production operation of the PostgreSQL adapter remain host responsibilities.",
		},
	}
	profile.ApplyConfig(cfg)
	return standards.ModuleDescriptor{
		ID:          "ifrs15",
		Name:        "IFRS 15",
		Version:     "1.1.0",
		Provides:    []standards.Capability{standards.CapRevenueRecognition},
		Description: "Limited IFRS 15 revenue measurement, variable consideration, financing component, contract modifications, posting workflows, and structured disclosure payloads.",
		Profile:     profile,
		Workflows: []standards.WorkflowDescriptor{
			{
				ID: "revenue-five-step-input-validation", Name: "Five-step input validation",
				Summary:        "Validate host-assessed inputs for supported revenue contracts and allocate transaction price.",
				Inputs:         []string{"host assessment of contract approval, enforceable rights, payment terms, commercial substance, and collectibility", "transaction price (fixed or variable with constraint)", "distinct performance obligations and standalone selling prices"},
				Steps:          []string{"validate contract-identification and collectibility assertions", "evaluate variable consideration and financing components if present", "validate distinct obligation inputs", "allocate transaction price by relative standalone selling prices"},
				Outputs:        []string{"validated contract", "allocated transaction prices"},
				RequirementIDs: []string{"IFRS15-5STEP-01", "IFRS15-ALLOC-01"},
			},
			{
				ID: "revenue-allocation", Name: "Revenue allocation",
				Summary:        "Validate a contract and allocate its transaction price across performance obligations.",
				Inputs:         []string{"contract/customer identifiers", "transaction price and currency", "performance obligations and standalone selling prices"},
				Steps:          []string{"validate contract and obligations", "allocate transaction price proportionally", "check allocation totals against rounded transaction price"},
				Outputs:        []string{"validated contract", "allocated transaction prices"},
				RequirementIDs: []string{"IFRS15-ALLOC-01"},
			},
			{
				ID: "revenue-satisfaction-posting", Name: "Revenue satisfaction posting",
				Summary:                "Recognize a host-measured satisfaction event only through a configured application posting capability and mapped ledger accounts.",
				Inputs:                 []string{"validated contract", "host-provided satisfaction event, amount, date, measurement basis, and evidence reference", "company, journal, revenue, contract-asset, and contract-liability mappings", "idempotent application-layer posting capability"},
				Steps:                  []string{"validate external evidence and obligation allocation", "construct a balanced journal draft from the real mapping", "post using the stable event idempotency key", "commit durable contract state only after posting succeeds"},
				Outputs:                []string{"confirmed contract state after successful posting and durable storage", "posted recognition journal entry"},
				RequirementIDs:         []string{"IFRS15-POST-01", "IFRS15-DURABLE-WORKFLOW"},
				RequiredCapabilities:   []standards.Capability{standards.CapLedgerPosting},
				ApplicationContract:    standards.ApplicationLedgerService,
				RequiresJournalMapping: true,
				ProducesJournalEntries: true,
			},
			{
				ID: "revenue-recognition-schedule", Name: "Revenue recognition schedule",
				Summary:        "Calculate dated recognition amounts for a supported performance obligation.",
				Inputs:         []string{"validated contract", "performance obligation", "schedule frequency"},
				Steps:          []string{"validate recognition pattern and dates", "calculate dated recognition amounts", "return schedule without posting"},
				Outputs:        []string{"recognition schedule"},
				RequirementIDs: []string{"IFRS15-SCHEDULE-01"},
			},
			{
				ID: "revenue-variable-consideration", Name: "Variable consideration estimation and constraining",
				Summary:        "Estimate variable consideration via Expected Value or Most Likely Amount and apply reversal constraint.",
				Inputs:         []string{"estimation method", "outcomes and probabilities", "constraint limit and rationale", "as of date"},
				Steps:          []string{"calculate unconstrained estimate", "apply constraining limit if reversal risk exists", "produce final transaction price component"},
				Outputs:        []string{"variable consideration estimate", "final transaction price amount"},
				RequirementIDs: []string{"IFRS15-VARIABLE-CONSIDERATION"},
			},
			{
				ID: "revenue-financing-component", Name: "Significant financing component measurement",
				Summary:        "Evaluate time value of money, practical expedient, and periodic compound interest.",
				Inputs:         []string{"contract nominal amount", "annual discount rate", "transfer date and payment date", "financing type"},
				Steps:          []string{"check 1-year practical expedient", "calculate present value or future value", "generate compound amortization schedule"},
				Outputs:        []string{"adjusted transaction price", "financing schedule", "periodic interest amounts"},
				RequirementIDs: []string{"IFRS15-FINANCING"},
			},
			{
				ID: "revenue-contract-modification", Name: "Contract modification accounting",
				Summary:        "Process contract modifications under separate contract, prospective, or cumulative catch-up models.",
				Inputs:         []string{"existing contract", "modification type, additional consideration, and additional obligations", "progress measure for catch-up"},
				Steps:          []string{"verify modification type conditions", "adjust or reallocate transaction price", "generate catch-up journal draft if cumulative catch-up"},
				Outputs:        []string{"updated contract with Modified status", "catch-up journal entry (if applicable)"},
				RequirementIDs: []string{"IFRS15-CONTRACT-MODIFICATION"},
			},
			{
				ID: "revenue-ip-license-lifecycle", Name: "IP license assessment lifecycle",
				Summary:        "Record dated IP license assessments, calculate reassessment movement by period, and retain evidenced cancellation state.",
				Inputs:         []string{"host-determined license type and rate", "dated assessment and period sales evidence", "progress and performance evidence", "cancellation decision and evidence"},
				Steps:          []string{"evaluate current fee and royalty recognition", "retain assessment history and same-period movement", "reject overlapping periods and assessments after cancellation"},
				Outputs:        []string{"dated license assessment history", "fixed-fee and royalty movement", "optional cancellation record"},
				RequirementIDs: []string{"IFRS15-IP-LICENSING-COMPLEX", "IFRS15-IP-LICENSE-LIFECYCLE"},
			},
			{
				ID: "revenue-disclosure", Name: "IFRS 15 structured disclosures",
				Summary:        "Generate structured note disclosures for revenue disaggregation, contract balances, and remaining performance obligations.",
				Inputs:         []string{"company ID", "reporting period", "functional currency"},
				Steps:          []string{"query durable contracts for period", "aggregate Point-in-Time and Over-Time revenues", "aggregate contract assets and liabilities", "compile remaining performance obligations"},
				Outputs:        []string{"disaggregation disclosure", "contract balances disclosure", "remaining obligations disclosure"},
				RequirementIDs: []string{"IFRS15-DISCLOSURE"},
			},
		},
	}
}

func (m *Module) Name() string {
	return "IFRS 15"
}

func (m *Module) Version() string {
	return "1.1.0"
}

func (m *Module) Dependencies() []string {
	return nil
}

func (m *Module) ValidateDependencies(ports standards.ModulePorts) error {
	if err := standards.ValidateStandardModulePorts(ports); err != nil {
		return fmt.Errorf("IFRS 15: %w", err)
	}
	return nil
}

func (m *Module) Initialize(ctx context.Context, ports standards.ModulePorts) error {
	if err := m.ValidateDependencies(ports); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ports = ports
	if m.store == nil {
		m.store = NewInMemoryContractStore()
	}
	return nil
}

func (m *Module) RegisterRules(registrar events.RuleRegistrar) error {
	// Posting rules require a configured workflow and journal mapping.
	return nil
}

func (m *Module) RunScheduledJobs(ctx context.Context, runner standards.ScheduledJobRunner) error {
	return nil
}

func (m *Module) Close(ctx context.Context) error {
	return nil
}

func (m *Module) ContractStore() ContractStore {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.store
}

func (m *Module) SetContractStore(store ContractStore) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store = store
}

// RevenuePostingAdapter adapts standards.StandardPostingCapability to the
// module's RevenuePostingApplication contract. Journal lines are passed
// directly: the module builds public journal.EntryLine values and never
// converts through an internal posting representation.
type RevenuePostingAdapter struct {
	poster      standards.StandardPostingCapability
	standardRef string
}

func NewRevenuePostingAdapter(poster standards.StandardPostingCapability) *RevenuePostingAdapter {
	return &RevenuePostingAdapter{
		poster:      poster,
		standardRef: "IFRS-15-REV-REC",
	}
}

func (a *RevenuePostingAdapter) PostRevenueEntry(
	ctx context.Context,
	entry journal.JournalEntry,
	idempotencyKey string,
) error {
	if a == nil || a.poster == nil {
		return fmt.Errorf("IFRS 15 posting: posting capability is required")
	}

	entityID := entry.ReferenceID
	if entityID == "" {
		entityID = uuid.UUID(entry.ID).String()
	}

	req := standards.StandardPostingRequest{
		EntryID:        entry.ID,
		StandardRef:    a.standardRef,
		EntityID:       entityID,
		IdempotencyKey: idempotencyKey,
		CompanyID:      entry.CompanyID,
		JournalID:      entry.JournalID,
		FiscalPeriodID: entry.FiscalPeriodID,
		EffectiveDate:  entry.EffectiveDate,
		PostingDate:    entry.PostingDate,
		Description:    entry.Description,
		Lines:          entry.Lines,
		Classification: entry.Classification,
	}

	_, err := a.poster.PostStandardEntry(ctx, req)
	return err
}

// NewRevenueWorkflow creates a production RevenueWorkflow wired to the module's
// standard posting capability and durable store.
func (m *Module) NewRevenueWorkflow(mapping RevenueJournalMapping, opts ...WorkflowOption) (*RevenueWorkflow, error) {
	m.mu.RLock()
	ports := m.ports
	store := m.store
	m.mu.RUnlock()

	if ports == nil || ports.Posting() == nil {
		return nil, fmt.Errorf("IFRS 15: module ports and posting capability are required")
	}

	adapter := NewRevenuePostingAdapter(ports.Posting())
	allOpts := make([]WorkflowOption, 0, len(opts)+1)
	if store != nil {
		allOpts = append(allOpts, WithWorkflowContractStore(store))
	}
	allOpts = append(allOpts, opts...)

	return NewRevenueWorkflow(mapping, adapter, allOpts...)
}
