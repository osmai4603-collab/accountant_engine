package ifrs9

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accounting_engine/pkg/spi/application"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/standards"
)

type Module struct {
	mu            sync.RWMutex
	ports         standards.ModulePorts
	profileConfig standards.StandardProfileConfig
}

var (
	_ standards.StandardModule  = (*Module)(nil)
	_ standards.DescribedModule = (*Module)(nil)
)

func (m *Module) Descriptor() standards.ModuleDescriptor {
	m.mu.RLock()
	cfg := m.profileConfig
	m.mu.RUnlock()
	profile := &standards.StandardProfile{
		Standard:      "IFRS 9",
		Edition:       "Not configured; host must select the applicable issued edition",
		Amendments:    []string{"Not configured; host must select applicable amendments"},
		EffectiveDate: "Not configured; host must supply the applicable effective date",
		Jurisdiction:  "Not configured; host must identify its reporting jurisdiction",
		Scope:         "Limited: host-approved financial-asset categories, effective-interest and fair-value subsequent measurement, simplified receivables ECL, reproducible scenario-weighted general ECL for amortised-cost/FVOCI exposures, and selected host-evidenced derecognition/modification/write-off drafts. Host-supplied classifications, transfer conclusions, staging evidence, risk estimates, and source snapshots are required.",
		SupportedRequirements: []standards.StandardRequirement{
			{ID: "IFRS9-ECL-SIMPLIFIED-01", Summary: "Calculate a simplified ECL allowance for receivables using supplied aging-bucket rates and existing allowance.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/ecl.go:Calculate", TestEvidence: "modules/ifrs9/ifrs9_test.go:TestCalculateProvisionMatrixAndAllowanceAdjustment"},
			{ID: "IFRS9-CLASSIFICATION-MEASUREMENT-01", Summary: "Apply host-approved amortised-cost, FVOCI, or FVTPL classifications with dated business-model/SPPI evidence and recorded reclassification decisions to subsequent measurement.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/classification.go:HostClassification.ValidateAt", TestEvidence: "modules/ifrs9/ifrs9_test.go:TestHostClassificationCategories"},
			{ID: "IFRS9-ECL-GENERAL-VERSIONED-01", Summary: "Calculate reproducible, scenario-weighted Stage 1/2/3 ECL for classified amortised-cost and FVOCI exposures using dated business-model/SPPI evidence, current source snapshots, computed EAD, and category-specific allowance movements.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/versioned.go:EvaluateVersionedECL", TestEvidence: "modules/ifrs9/ifrs9_test.go:TestEvaluateVersionedECLGolden"},
			{ID: "IFRS9-ECL-POSTING-01", Summary: "Post ECL and subsequent-measurement journal drafts through the public application service using explicit account mappings and idempotency.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/classification.go:PostCategorizedVersionedECLThroughApplication", TestEvidence: "modules/ifrs9/ifrs9_test.go:TestPostCategorizedVersionedECLThroughApplication"},
			{ID: "IFRS9-DERECOGNITION", Summary: "Apply host-evidenced full, partial, or no-transfer conclusions, modification and write-off measurements, retained carrying amounts, and balanced journal drafts.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/enterprise.go:BuildDerecognitionJournal", TestEvidence: "modules/ifrs9/coverage_r2_enterprise_test.go:TestDerecognitionPartialTransferAndBalancedJournal"},
			{ID: "IFRS9-HEDGE-ACCOUNTING", Summary: "Apply host-documented fair-value and cash-flow hedge relationships using an approved dollar-offset method, host-confirmed economic relationship and credit-risk conditions, then calculate OCI/P&L movements.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/enterprise.go:EvaluateHedgeEffectiveness", TestEvidence: "modules/ifrs9/enterprise_test.go:TestIFRS9EnterpriseCapabilities"},
			{ID: "IFRS9-INDEPENDENT-VALIDATION", Summary: "Require an explicitly independent reviewer, hashed validation report, recorded approval, and unexpired validation before model activation.", Status: standards.RequirementLimited, Implementation: "modules/ifrs9/enterprise.go:ValidateModelGovernanceAt", TestEvidence: "modules/ifrs9/enterprise_test.go:TestIFRS9EnterpriseCapabilities"},
		},
		Exclusions: []string{
			"The host alone decides business-model and SPPI outcomes; this module validates references and applies the supplied final classification without independent judgment.",
			"Autonomous SICR/default assessment without host risk inputs and independent external audit sign-off.",
			"Hedge rebalancing, termination, OCI recycling, basis adjustment, durable designation history, and hedge journal posting are not covered by the current single-period dollar-offset evaluator.",
		},
	}
	profile.ApplyConfig(cfg)
	return standards.ModuleDescriptor{
		ID:          "ifrs9",
		Name:        "IFRS 9",
		Version:     "1.0.0",
		Provides:    []standards.Capability{standards.CapFinancialInstruments},
		Description: "IFRS 9 classification, subsequent-measurement, ECL, derecognition, hedge accounting, and model governance workflows.",
		Profile:     profile,
		Workflows: []standards.WorkflowDescriptor{
			{
				ID: "receivables-ecl-measurement", Name: "Receivables ECL measurement",
				Summary:        "Measure a simplified receivables allowance from host-supplied exposures, matrix rates, and existing allowance.",
				Inputs:         []string{"measurement date", "receivable exposures and aging", "provision matrix rates", "existing allowance"},
				Steps:          []string{"validate configuration and measurement date", "classify exposures by aging bucket", "calculate required allowance and adjustment"},
				Outputs:        []string{"per-receivable ECL results", "required allowance", "allowance adjustment"},
				RequirementIDs: []string{"IFRS9-ECL-SIMPLIFIED-01"},
			},
			{
				ID: "versioned-general-ecl-measurement", Name: "Versioned general ECL measurement",
				Summary:        "Calculate a deterministic, scenario-weighted Stage 1/2/3 allowance from host-classified AC/FVOCI exposures without persistence or posting.",
				Inputs:         []string{"evaluation date", "model version and named assumptions", "source snapshot reference and hash", "host classification and assessment references", "exposures with prior stage and stage evidence", "scenario weights and PD estimates", "LGD, ledger balance, undrawn commitments, remaining life, EIR, and per-exposure existing allowance"},
				Steps:          []string{"validate host classification, provenance, and explicit scenario assumptions", "compute EAD from ledger balance plus undrawn commitments", "assess bounded stage transitions", "calculate scenario-weighted ECL and EIR discount", "fingerprint all source, classification, risk, balance, and allowance inputs"},
				Outputs:        []string{"per-exposure ECL, EAD, and stage transition", "required and existing allowance by category", "allowance change by category", "reproducible input fingerprint"},
				RequirementIDs: []string{"IFRS9-ECL-GENERAL-VERSIONED-01"},
			},
			{
				ID: "financial-asset-subsequent-measurement", Name: "Financial asset subsequent measurement",
				Summary:                "Apply host-approved AC/FVOCI/FVTPL classification, effective-interest rules, and fair-value routing, then post the balanced draft through the application service.",
				Inputs:                 []string{"host-approved category and business-model/SPPI evidence references", "initial carrying amount and dated contractual cash flows or approved EIR", "opening gross carrying amount and allowance", "stage, measurement period, principal repayments, and fair value where required", "company, journal, and category-specific account mappings", "authorized application principal"},
				Steps:                  []string{"validate the host classification and measurement inputs", "derive EIR from dated contractual cash flows when supplied", "apply effective interest to AC/FVOCI and net carrying amount for Stage 3", "route FVOCI remeasurement to OCI or FVTPL remeasurement to P&L", "build and post a balanced idempotent journal through the public application service"},
				Outputs:                []string{"measured carrying amount and interest income", "fair-value movement by destination", "posted application journal"},
				RequirementIDs:         []string{"IFRS9-CLASSIFICATION-MEASUREMENT-01", "IFRS9-ECL-POSTING-01"},
				RequiredCapabilities:   []standards.Capability{standards.CapLedgerPosting},
				ApplicationContract:    standards.ApplicationLedgerService,
				RequiresJournalMapping: true,
				ProducesJournalEntries: true,
			},
			{
				ID: "versioned-general-ecl-posting", Name: "Versioned general ECL posting",
				Summary:                "Post AC and FVOCI allowance changes in one balanced journal through the public application service.",
				Inputs:                 []string{"completed versioned general ECL result", "AC impairment/allowance and FVOCI impairment/OCI-reserve mappings", "company and journal identifiers", "authorized application principal"},
				Steps:                  []string{"build category-specific impairment movements", "combine AC and FVOCI movements into one idempotent journal draft", "create and post the draft through the public application service"},
				Outputs:                []string{"posted category-specific ECL journal"},
				RequirementIDs:         []string{"IFRS9-ECL-GENERAL-VERSIONED-01", "IFRS9-ECL-POSTING-01"},
				RequiredCapabilities:   []standards.Capability{standards.CapLedgerPosting},
				ApplicationContract:    standards.ApplicationLedgerService,
				RequiresJournalMapping: true,
				ProducesJournalEntries: true,
			},
			{
				ID: "financial-asset-derecognition", Name: "Financial asset derecognition and modification",
				Summary:        "Apply a host-documented transfer, modification, or write-off conclusion and build a balanced journal draft; the host posts it.",
				Inputs:         []string{"instrument and idempotent event IDs", "gross carrying amount and loss allowance", "host conclusion, rationale, source, and evidence reference", "fair values and consideration where a transfer occurs", "company account and journal mappings"},
				Steps:          []string{"validate host evidence and carrying amounts", "allocate carrying amount and loss allowance for partial transfer", "calculate gain/loss and retained balances", "build a balanced journal draft using the event ID"},
				Outputs:        []string{"derecognition result with retained balances", "balanced journal draft for host posting"},
				RequirementIDs: []string{"IFRS9-DERECOGNITION"},
			},
			{
				ID: "hedge-effectiveness-assessment", Name: "Hedge effectiveness assessment",
				Summary:        "Calculate a host-documented single-period fair-value or cash-flow hedge movement using the approved dollar-offset method.",
				Inputs:         []string{"hedge relationship and item identifiers", "documentation, objective, ratio, and dated assessment source", "host-confirmed economic relationship and credit-risk conditions", "instrument and hedged-item changes"},
				Steps:          []string{"validate designation evidence and host eligibility conclusions", "reject non-offsetting changes", "calculate OCI and P&L split for the supported hedge type"},
				Outputs:        []string{"dated hedge assessment result", "effective OCI portion and ineffectiveness or fair-value P&L movement"},
				RequirementIDs: []string{"IFRS9-HEDGE-ACCOUNTING"},
			},
		},
	}
}

func (m *Module) Name() string {
	return "IFRS 9"
}

func (m *Module) Version() string {
	return "1.0.0"
}

func (m *Module) Dependencies() []string {
	return nil
}

func (m *Module) ValidateDependencies(ports standards.ModulePorts) error {
	if err := standards.ValidateStandardModulePorts(ports); err != nil {
		return fmt.Errorf("IFRS 9: %w", err)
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
	return nil
}

func (m *Module) PostSubsequentMeasurement(
	ctx context.Context,
	result MeasurementResult,
	accounts MeasurementAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	m.mu.RLock()
	ports := m.ports
	m.mu.RUnlock()
	if ports == nil || ports.Application() == nil || ports.Posting() == nil {
		return publicapplication.EntryResult{}, fmt.Errorf("IFRS 9: module ports and application service are required")
	}

	entry, err := BuildMeasurementEntry(result, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}

	req := standards.StandardPostingRequest{
		EntryID:            entry.ID,
		StandardRef:        "IFRS-9-SUBSEQUENT-MEASUREMENT",
		EntityID:           result.InstrumentID.String(),
		IdempotencyKey:     idempotencyKey,
		CompanyID:          types.CompanyID(companyID),
		JournalID:          types.JournalID(journalID),
		FiscalPeriodID:     entry.FiscalPeriodID,
		EffectiveDate:      entry.EffectiveDate,
		PostingDate:        entry.PostingDate,
		Description:        entry.Description,
		Lines:              entry.Lines,
		Classification:     journal.EntryClassRegular,
		AdjustingEntryType: entry.AdjustingEntryType,
	}

	return ports.Posting().PostStandardEntry(ctx, req)
}

func (m *Module) PostVersionedECL(
	ctx context.Context,
	result VersionedECLResult,
	accounts ECLCategoryAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	m.mu.RLock()
	ports := m.ports
	m.mu.RUnlock()
	if ports == nil || ports.Application() == nil || ports.Posting() == nil {
		return publicapplication.EntryResult{}, fmt.Errorf("IFRS 9: module ports and application service are required")
	}

	entry, err := BuildVersionedECLApplicationEntry(result, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}

	entityID := result.InputFingerprint
	if entityID == "" {
		entityID = entry.ReferenceID
	}

	req := standards.StandardPostingRequest{
		EntryID:            entry.ID,
		StandardRef:        "IFRS-9-ECL",
		EntityID:           entityID,
		IdempotencyKey:     idempotencyKey,
		CompanyID:          types.CompanyID(companyID),
		JournalID:          types.JournalID(journalID),
		FiscalPeriodID:     entry.FiscalPeriodID,
		EffectiveDate:      entry.EffectiveDate,
		PostingDate:        entry.PostingDate,
		Description:        entry.Description,
		Lines:              entry.Lines,
		Classification:     journal.EntryClassRegular,
		AdjustingEntryType: entry.AdjustingEntryType,
	}

	return ports.Posting().PostStandardEntry(ctx, req)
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
