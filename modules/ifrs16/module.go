package ifrs16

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
	disclosures   standards.DisclosureProvider
	profileConfig standards.StandardProfileConfig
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
		Standard:      "IFRS 16",
		Edition:       "Not configured; host must select the applicable issued edition",
		Amendments:    []string{"Not configured; host must select applicable amendments"},
		EffectiveDate: "Not configured; host must supply the applicable effective date",
		Jurisdiction:  "Not configured; host must identify its reporting jurisdiction",
		Scope:         "Limited: lessee initial measurement, dated liability/ROU schedules, evidenced modification routing, tenant-isolated PostgreSQL persistence for lessee contract snapshots, and structured disclosure payload builders; host-classified lessor, sale-and-leaseback, sublease, and exemption measurements. Lease classification, policy elections, and contract identification remain host decisions.",
		SupportedRequirements: []standards.StandardRequirement{
			{ID: "IFRS16-IDENTIFICATION-01", Summary: "Validate the host's dated decision whether an arrangement contains a lease and allocate consideration across evidenced lease and non-lease components using relative standalone selling prices.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/identification.go:EvaluateLeaseIdentification", TestEvidence: "modules/ifrs16/identification_test.go:TestEvaluateLeaseIdentificationSeparatesComponentsAndBalancesAllocation"},
			{ID: "IFRS16-INITIAL-01", Summary: "Measure initial lease liability and right-of-use asset from supplied payment terms, dated host evidence for the implicit or incremental borrowing rate, and any measured dismantling provision.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/lease.go:NewLeaseContractWithInitialMeasurementEvidence", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestLeaseInitialMeasurementEvidenceAndDismantlingProvision"},
			{ID: "IFRS16-SCHEDULE-01", Summary: "Calculate dated interest, principal, liability, and ROU depreciation schedules.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/amortization.go:BuildAmortizationSchedule", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestLeaseContractPVAndSchedule"},
			{ID: "IFRS16-MODIFICATION-01", Summary: "Validate the host's documented separate/non-separate modification decision; create a separate lease measurement or remeasure supplied remaining cash flows, with proportional ROU derecognition and gain/loss for a partial scope reduction.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/modification_lifecycle.go:EvaluateLeaseModification", TestEvidence: "modules/ifrs16/modification_lifecycle_test.go:TestNonSeparateScopeReductionDerecognizesROUProportionally"},
			{ID: "IFRS16-REASSESSMENT-01", Summary: "Validate the host's dated lease reassessment reason, apply the required original or revised discount rate, and create a balanced reassessment draft with a distinct idempotency key.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/reassessment_lifecycle.go:EvaluateLeaseReassessment", TestEvidence: "modules/ifrs16/reassessment_lifecycle_test.go:TestEvaluateLeaseReassessmentSelectsDiscountRateByReason"},
			{ID: "IFRS16-TERMINATION-01", Summary: "Require dated host evidence for full lease termination, measure derecognized balances and settlement gain/loss, and generate a balanced draft with a stable termination reference.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/termination_lifecycle.go:EvaluateLeaseTermination", TestEvidence: "modules/ifrs16/termination_lifecycle_test.go:TestEvaluateLeaseTerminationValidatesEvidenceAndBuildsBalancedEntry"},
			{ID: "IFRS16-LESSOR-OPERATING-01", Summary: "Apply a dated host-evidenced operating classification, recognize lease income straight-line, and continue depreciation of the retained leased asset.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/lessor_evidence.go:NewOperatingLeaseContractWithEvidence", TestEvidence: "modules/ifrs16/lessor_evidence_test.go:TestLessorClassificationAndImplicitRateRequireHostEvidence"},
			{ID: "IFRS16-LESSOR-FINANCE-01", Summary: "Apply a dated host-evidenced finance classification, require a sourced implicit rate, measure net investment, and allocate finance income over the term.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/lessor_evidence.go:NewFinanceLeaseContractWithEvidence", TestEvidence: "modules/ifrs16/lessor_evidence_test.go:TestLessorClassificationAndImplicitRateRequireHostEvidence"},
			{ID: "IFRS16-EXEMPTION-SHORTTERM-01", Summary: "Validate a host-elected short-term exemption at an asset-class policy scope for a term of at most twelve months without a purchase option; charge payments to profit or loss straight-line with an accrued/prepaid contra.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/exemption_evidence.go:NewExemptibleLeaseWithElectionEvidence", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestExemptionElectionEvidenceUsesStandardElectionScope"},
			{ID: "IFRS16-EXEMPTION-LOWVALUE-01", Summary: "Validate a host-elected low-value exemption at a lease-by-lease policy scope for underlying assets at or below a host-configurable individual-value threshold.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/exemption_evidence.go:NewExemptibleLeaseWithElectionEvidence", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestExemptionElectionEvidenceUsesStandardElectionScope"},
			{ID: "IFRS16-DISCLOSURE-PAYLOAD-01", Summary: "Build structured IFRS 16 disclosure payloads for the P9-05 framework: lease expense and income from host-supplied balances, and the future lease payments maturity analysis derived from the lessee schedule.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/disclosures.go:BuildLeaseExpenseDisclosure", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestBuildLeaseExpenseDisclosure"},
			{ID: "IFRS16-POSTING-WORKFLOW", Summary: "Post lessee, lessor, and exemption lease drafts through the public application service with real account mappings and idempotency.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/module.go:PostCommencement", TestEvidence: "modules/ifrs16/ifrs16_test.go:TestIFRS16PostingWorkflow"},
			{ID: "IFRS16-LEASE-STORE", Summary: "Persist validated lessee lease snapshots in a tenant-isolated PostgreSQL store with soft deletion and non-reusable references.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/postgresstore/store.go:ContractStore", TestEvidence: "modules/ifrs16/postgresstore/store_test.go:TestPostgresLeaseContractStoreRoundTripTenantIsolationAndSoftDelete"},
			{ID: "IFRS16-SALE-LEASEBACK", Summary: "Validate host evidence for the IFRS 15 transfer, asset fair value and market lease payments; measure retained ROU, lease liability, and separate off-market financing or prepayment.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/enterprise.go:EvaluateSaleAndLeasebackWithEvidence", TestEvidence: "modules/ifrs16/enterprise_test.go:TestSaleAndLeasebackEvidenceSeparatesLeaseLiabilityAndOffMarketTerms"},
			{ID: "IFRS16-SUBLEASE-01", Summary: "Use the host's dated operating/finance sublease classification and derecognized ROU proportion to measure net investment and any gain or loss.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/enterprise.go:ClassifyAndMeasureSubleaseWithEvidence", TestEvidence: "modules/ifrs16/enterprise_test.go:TestSubleaseEvidenceAllocatesDerecognizedROUProportion"},
			{ID: "IFRS16-DISCLOSURE-PROVIDER", Summary: "Module-level DisclosureProvider retrieval for IFRS 16.", Status: standards.RequirementLimited, Implementation: "modules/ifrs16/enterprise.go:Module.GetDisclosures", TestEvidence: "modules/ifrs16/enterprise_test.go:TestIFRS16EnterpriseCapabilities"},
		},
		Exclusions: []string{
			"The host determines whether an arrangement contains a lease and classifies identified components; this module validates and records that judgment with evidence but does not replace it.",
			"Completeness of the lease population, lessee component-separation election by asset class, exemption eligibility/election policy, legal/commercial judgment, modification classification, discount rate selection, and dismantling provision measurement remain host responsibilities.",
			"The PostgreSQL adapter persists lessee lease contract snapshots only; lessor, exemption, sale-and-leaseback, and sublease lifecycles and lease posting are not made atomic by this store.",
		},
	}
	profile.ApplyConfig(cfg)
	return standards.ModuleDescriptor{
		ID:          "ifrs16",
		Name:        "IFRS 16",
		Version:     "1.1.0",
		Provides:    []standards.Capability{standards.CapLeaseAccounting},
		Description: "Lessee, lessor, exemption, sale-and-leaseback, sublease, reassessment, impairment, and disclosure workflows.",
		Profile:     profile,
		Workflows: []standards.WorkflowDescriptor{
			{
				ID: "lease-identification", Name: "Host-evidenced lease identification",
				Summary:        "Record the host's decision and evidence for an arrangement and allocate consideration across identified lease and non-lease components.",
				Inputs:         []string{"arrangement and assessment source/reference/date", "host evidence for identified asset and control over use", "host-classified components with standalone prices and evidence", "total consideration"},
				Steps:          []string{"validate the host's contains-lease decision and evidence", "validate separate lease and non-lease component inputs", "allocate consideration by relative standalone selling price with deterministic minor-unit rounding"},
				Outputs:        []string{"dated lease-identification result", "balanced component consideration allocations"},
				RequirementIDs: []string{"IFRS16-IDENTIFICATION-01"},
			},
			{
				ID: "lease-initial-measurement", Name: "Lease initial measurement",
				Summary:        "Validate supplied lessee lease terms and calculate initial liability and ROU asset; the evidence-aware constructor requires a dated host-selected rate and records any measured restoration provision.",
				Inputs:         []string{"commencement date", "payment schedule", "discount rate with kind, source, reference, rationale, and validity dates", "direct costs, prepayments, incentives, and measured dismantling provision with evidence", "useful life"},
				Steps:          []string{"validate payment terms, currencies, and rate evidence at commencement", "calculate present value of payments on Actual/365", "calculate initial ROU asset including a supplied dismantling provision"},
				Outputs:        []string{"initial lease liability", "initial ROU asset"},
				RequirementIDs: []string{"IFRS16-INITIAL-01"},
			},
			{
				ID: "lease-amortization-schedule", Name: "Lease amortization schedule",
				Summary:        "Calculate the liability roll-forward and ROU depreciation schedule without posting.",
				Inputs:         []string{"validated lease contract"},
				Steps:          []string{"calculate period interest and principal", "roll forward the liability", "calculate ROU depreciation"},
				Outputs:        []string{"dated liability and ROU schedule"},
				RequirementIDs: []string{"IFRS16-SCHEDULE-01"},
			},
			{
				ID: "lease-modification-remeasurement", Name: "Lease modification remeasurement",
				Summary:        "Route a host-evidenced modification to a new separate lease or to non-separate remeasurement; the module does not decide the legal or accounting classification.",
				Inputs:         []string{"lease and modification references", "host decision, assessment source/reference/date and rationale", "new separate lease terms or existing lease remaining payments and carrying amounts", "dated revised discount rate evidence for non-separate modification"},
				Steps:          []string{"validate host assessment evidence", "for separate changes, measure a distinct lease contract", "for non-separate changes, discount remaining payments on Actual/365", "for a partial scope decrease, derecognize the host-assessed ROU proportion and calculate gain/loss"},
				Outputs:        []string{"host assessment record", "new separate lease contract or non-separate remeasurement result including any scope reduction"},
				RequirementIDs: []string{"IFRS16-MODIFICATION-01"},
			},
			{
				ID: "lease-liability-reassessment", Name: "Lease liability reassessment",
				Summary:        "Remeasure supplied cash flows using the evidenced discount-rate rule for the host-classified reason for reassessment.",
				Inputs:         []string{"lease and reassessment references", "host reason, source/reference/date and rationale", "remaining contractual payments and carrying balances", "revised rate evidence only when required by the reassessment reason"},
				Steps:          []string{"validate the host assessment and its effective date", "use the original rate for index/rate or residual-value-guarantee changes", "use a revised evidenced rate for floating-rate, lease-term, or purchase-option reassessments", "adjust the ROU asset and recognize any excess liability reduction when ROU reaches zero"},
				Outputs:        []string{"dated reassessment result and rate basis", "balanced journal draft with reassessment-specific idempotency operation"},
				RequirementIDs: []string{"IFRS16-REASSESSMENT-01"},
			},
			{
				ID: "lease-termination", Name: "Full lease termination",
				Summary:        "Record the host's evidenced full termination decision and measure the resulting gain or loss.",
				Inputs:         []string{"stable lease and termination references", "effective date and host assessment source/reference/date/rationale", "carrying liability and ROU balances", "settlement payment"},
				Steps:          []string{"validate dated termination evidence", "derecognize liability and ROU", "calculate settlement gain/loss", "build a balanced journal draft"},
				Outputs:        []string{"termination result with provenance", "balanced draft keyed to termination reference"},
				RequirementIDs: []string{"IFRS16-TERMINATION-01"},
			},
			{
				ID: "lessor-operating-lease-income", Name: "Lessor operating lease income",
				Summary:        "Calculate straight-line operating lease income, the deferred/accrued rent contra, and continued depreciation of the retained leased asset from host-approved classification.",
				Inputs:         []string{"commencement date", "host operating classification evidence", "lease receipts", "leased asset cost", "initial direct costs", "depreciation periods"},
				Steps:          []string{"validate dated host classification and receipts", "spread consideration straight-line over the lease term", "roll forward the asset and the deferred/accrued rent contra"},
				Outputs:        []string{"dated straight-line income schedule", "asset depreciation", "deferred-income or accrued-rent balance"},
				RequirementIDs: []string{"IFRS16-LESSOR-OPERATING-01"},
			},
			{
				ID: "lessor-finance-lease-measurement", Name: "Lessor finance lease measurement",
				Summary:        "Measure the net investment in the lease and allocate finance income at the implicit rate from a host-approved finance classification.",
				Inputs:         []string{"commencement date", "host finance classification evidence", "implicit rate with dated source/reference and rationale", "lease receipts", "unguaranteed residual value", "asset carrying amount", "initial direct costs"},
				Steps:          []string{"validate dated host classification and implicit rate evidence", "discount receipts and residual at the implicit rate", "derecognize the asset and recognize the net investment", "allocate finance income over the term"},
				Outputs:        []string{"net investment in lease", "derecognition gain or loss", "dated finance income schedule closing at the residual value"},
				RequirementIDs: []string{"IFRS16-LESSOR-FINANCE-01"},
			},
			{
				ID: "lease-exemption-expense", Name: "Lessee exemption expense",
				Summary:        "Apply a host-elected short-term or low-value exemption and charge payments to profit or loss straight-line instead of recognizing a ROU asset and liability.",
				Inputs:         []string{"commencement date", "payments", "host policy election with date/source/reference/rationale and election scope", "lease term months", "purchase option", "asset fair value and low-value threshold for low-value leases"},
				Steps:          []string{"validate host election evidence and required scope (asset class for short-term; lease by lease for low-value)", "validate mechanical eligibility for the elected exemption", "spread total payments straight-line over the lease term", "track accrued or prepaid difference against cash"},
				Outputs:        []string{"dated exemption expense schedule", "accrued lease expense or prepaid lease balance"},
				RequirementIDs: []string{"IFRS16-EXEMPTION-SHORTTERM-01", "IFRS16-EXEMPTION-LOWVALUE-01"},
			},
			{
				ID: "lease-disclosure-payloads", Name: "Lease disclosure payloads",
				Summary:        "Build IFRS 16 structured disclosure payloads for the P9-05 framework from host-supplied balances and the lessee schedule; not a company-data retrieval provider.",
				Inputs:         []string{"company, period, and currency", "host-supplied lease expense and income balances", "lease liability carrying amount and maturity buckets or a lessee contract"},
				Steps:          []string{"validate scope and currency consistency", "serialize supplied balances into the structured note", "derive undiscounted maturity bands from the lessee schedule where supplied"},
				Outputs:        []string{"lease expense and income disclosure payload", "future lease payments maturity disclosure payload"},
				RequirementIDs: []string{"IFRS16-DISCLOSURE-PAYLOAD-01"},
			},
			{
				ID: "sale-and-leaseback-assessment", Name: "Sale-and-leaseback assessment",
				Summary:        "Apply the host's dated IFRS 15 transfer conclusion and separate retained-use measurement from off-market sale or lease terms.",
				Inputs:         []string{"transfer conclusion and assessment evidence", "asset carrying amount and supported fair value", "lease liability PV and market lease payment PV", "selected off-market measurement basis and evidence"},
				Steps:          []string{"validate host assessment evidence", "if no sale, recognize financing liability equal to proceeds", "if sale, calculate the retained ROU and gain portion", "classify off-market amount as lease prepayment or additional financing"},
				Outputs:        []string{"retained ROU asset", "lease liability", "recognized gain/loss", "off-market prepayment or additional financing"},
				RequirementIDs: []string{"IFRS16-SALE-LEASEBACK"},
			},
			{
				ID: "sublease-assessment", Name: "Intermediate lessor sublease assessment",
				Summary:        "Apply the host's dated sublease classification and allocated head-lease ROU proportion.",
				Inputs:         []string{"host operating/finance classification with evidence", "head-lease ROU carrying value", "sublease receipts PV", "host-assessed ROU derecognition proportion"},
				Steps:          []string{"validate assessment dates and references", "for a finance sublease, calculate net investment and derecognized ROU", "calculate the resulting gain or loss"},
				Outputs:        []string{"classification evidence", "net investment", "derecognized ROU", "gain or loss"},
				RequirementIDs: []string{"IFRS16-SUBLEASE-01"},
			},
			{
				ID: "lease-contract-persistence", Name: "Lessee lease contract persistence",
				Summary:        "Persist validated lessee lease snapshots using the configured PostgreSQL tenant context.",
				Inputs:         []string{"company ID", "stable lease reference", "validated lease contract"},
				Steps:          []string{"recompute and validate commencement measurements", "save or update the active tenant lease snapshot", "read/list or soft-delete while preventing reference reuse"},
				Outputs:        []string{"durable lease contract snapshot", "tenant-isolated lookup result"},
				RequirementIDs: []string{"IFRS16-LEASE-STORE"},
			},
		},
	}
}

func (m *Module) Name() string {
	return "IFRS 16"
}

func (m *Module) Version() string {
	return "1.1.0"
}

func (m *Module) Dependencies() []string {
	return nil
}

func (m *Module) ValidateDependencies(ports standards.ModulePorts) error {
	if err := standards.ValidateStandardModulePorts(ports); err != nil {
		return fmt.Errorf("IFRS 16: %w", err)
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

// postStandardEntry adapts a locally built journal draft to the public posting
// capability. Lines are already journal.EntryLine values and are passed through
// without conversion.
func (m *Module) postStandardEntry(
	ctx context.Context,
	entry journal.JournalEntry,
	standardRef, entityID, idempotencyKey string,
) (publicapplication.EntryResult, error) {
	m.mu.RLock()
	ports := m.ports
	m.mu.RUnlock()
	if ports == nil || ports.Application() == nil || ports.Posting() == nil {
		return publicapplication.EntryResult{}, fmt.Errorf("IFRS 16: module ports, application service, and posting capability are required")
	}

	req := standards.StandardPostingRequest{
		EntryID:        entry.ID,
		StandardRef:    standardRef,
		EntityID:       entityID,
		IdempotencyKey: idempotencyKey,
		CompanyID:      types.CompanyID(entry.CompanyID),
		JournalID:      types.JournalID(entry.JournalID),
		EffectiveDate:  entry.EffectiveDate,
		PostingDate:    entry.PostingDate,
		Description:    entry.Description,
		Lines:          entry.Lines,
		Classification: journal.EntryClassRegular,
	}
	return ports.Posting().PostStandardEntry(ctx, req)
}

func (m *Module) PostCommencement(
	ctx context.Context,
	contract LeaseContract,
	accounts LeaseAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildCommencementEntry(contract, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-LEASE-COMMENCEMENT", entry.ReferenceID, idempotencyKey)
}

func (m *Module) PostPayment(
	ctx context.Context,
	contractRef string,
	period SchedulePeriod,
	accounts LeaseAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildPaymentEntry(period, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-LEASE-PAYMENT", contractRef, idempotencyKey)
}

func (m *Module) PostDepreciation(
	ctx context.Context,
	contractRef string,
	period SchedulePeriod,
	accounts LeaseAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildDepreciationEntry(period, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-LEASE-DEPRECIATION", contractRef, idempotencyKey)
}

func (m *Module) PostLessorOperatingIncome(
	ctx context.Context,
	contractRef string,
	period StraightLineLeasePeriod,
	accounts LessorAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildLessorOperatingIncomeEntry(period, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-LESSOR-OPERATING", contractRef, idempotencyKey)
}

func (m *Module) PostLessorFinanceCommencement(
	ctx context.Context,
	contract FinanceLeaseContract,
	accounts LessorAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildLessorFinanceCommencementEntry(contract, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-LESSOR-FINANCE", entry.ReferenceID, idempotencyKey)
}

func (m *Module) PostExemptionExpense(
	ctx context.Context,
	leaseRef string,
	period ExemptionPeriod,
	accounts ExemptionAccounts,
	companyID, journalID uuid.UUID,
	createdBy string,
	idempotencyKey string,
) (publicapplication.EntryResult, error) {
	entry, err := BuildExemptionExpenseEntry(period, accounts, companyID, journalID, createdBy)
	if err != nil {
		return publicapplication.EntryResult{}, err
	}
	return m.postStandardEntry(ctx, entry, "IFRS-16-EXEMPTION", leaseRef, idempotencyKey)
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
