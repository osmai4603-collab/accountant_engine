package standards

import (
	"fmt"
	"strings"
	"time"
)

// ModuleID is a unique, machine-readable identifier for a module
// (e.g., "ifrs15", "ias12", "ifrs16", "ifrs9").
type ModuleID string

// Capability is a unique identifier for a business or accounting feature
// provided by one or more modules (e.g., "revenue_recognition", "deferred_tax").
type Capability string

const (
	CapLedgerPosting       Capability = "ledger_posting"
	CapMasterData          Capability = "masterdata_management"
	CapReporting           Capability = "reporting"
	CapGovernance          Capability = "governance"
	CapAuditTrail          Capability = "audit_trail"
	CapApproval            Capability = "approval_fingerprint"
	CapCurrencyTranslation Capability = "currency_translation"
	CapScheduledJobs       Capability = "scheduled_jobs"

	CapReconciliation Capability = "reconciliation"
	CapConsolidation  Capability = "consolidation"

	CapRevenueRecognition   Capability = "revenue_recognition"
	CapDeferredTax          Capability = "deferred_tax"
	CapLeaseAccounting      Capability = "lease_accounting"
	CapFinancialInstruments Capability = "financial_instruments"
)

type RequirementStatus string

const (
	RequirementNotStarted     RequirementStatus = "not_started"
	RequirementLimited        RequirementStatus = "limited"
	RequirementSupported      RequirementStatus = "supported"
	RequirementVerified       RequirementStatus = "verified"
	RequirementOutOfScope     RequirementStatus = "out_of_scope"
	RequirementNotImplemented RequirementStatus = "not_implemented"
	// RequirementPartial is kept for reading older descriptors. New descriptors
	// should use RequirementLimited so there is one status for bounded support.
	RequirementPartial RequirementStatus = "partial"
)

type ApplicationContract string

const (
	ApplicationLedgerService ApplicationContract = "pkg/spi/application.Service"
)

// StandardRequirement ties a bounded accounting requirement to its code and
// test evidence, or explicitly marks it as not implemented.
type StandardRequirement struct {
	ID                  string            `json:"id"`
	Summary             string            `json:"summary"`
	Status              RequirementStatus `json:"status"`
	Implementation      string            `json:"implementation,omitempty"`
	TestEvidence        string            `json:"test_evidence,omitempty"`
	Owner               string            `json:"owner,omitempty"`
	Phase               string            `json:"phase,omitempty"`
	Reason              string            `json:"reason,omitempty"`
	ReviewerID          string            `json:"reviewer_id,omitempty"`
	IndependentReviewer bool              `json:"independent_reviewer,omitempty"`
	ReviewedAt          string            `json:"reviewed_at,omitempty"`
	ReviewEvidence      string            `json:"review_evidence,omitempty"`
	ApprovalEvidence    string            `json:"approval_evidence,omitempty"`
}

// StandardProfile makes the standards and jurisdictional scope of a module
// explicit. "Not configured" values are declarations that activation requires
// host configuration, not defaults.
type StandardProfile struct {
	Standard                  string                `json:"standard"`
	Edition                   string                `json:"edition"`
	Amendments                []string              `json:"amendments"`
	EffectiveDate             string                `json:"effective_date"`
	Jurisdiction              string                `json:"jurisdiction"`
	Scope                     string                `json:"scope"`
	SupportedRequirements     []StandardRequirement `json:"supported_requirements"`
	UnimplementedRequirements []StandardRequirement `json:"unimplemented_requirements,omitempty"`
	Exclusions                []string              `json:"exclusions"`
}

// StandardProfileConfig carries host-supplied edition, amendments, effective
// date, and reporting jurisdiction applied uniformly across standard modules.
type StandardProfileConfig struct {
	Edition       string   `json:"edition"`
	Amendments    []string `json:"amendments"`
	EffectiveDate string   `json:"effective_date"`
	Jurisdiction  string   `json:"jurisdiction"`
}

// ApplyConfig overrides any non-empty host-configured standard profile fields.
func (p *StandardProfile) ApplyConfig(cfg StandardProfileConfig) {
	if p == nil {
		return
	}
	if v := strings.TrimSpace(cfg.Edition); v != "" {
		p.Edition = v
	}
	if len(cfg.Amendments) > 0 {
		p.Amendments = append([]string(nil), cfg.Amendments...)
	}
	if v := strings.TrimSpace(cfg.EffectiveDate); v != "" {
		p.EffectiveDate = v
	}
	if v := strings.TrimSpace(cfg.Jurisdiction); v != "" {
		p.Jurisdiction = v
	}
}

// Validate checks a complete host-selected standard profile configuration.
func (cfg StandardProfileConfig) Validate() error {
	if strings.TrimSpace(cfg.Edition) == "" ||
		strings.TrimSpace(cfg.EffectiveDate) == "" ||
		strings.TrimSpace(cfg.Jurisdiction) == "" ||
		len(cfg.Amendments) == 0 {
		return fmt.Errorf("standards: profile config requires edition, amendments, effective date, and jurisdiction")
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(cfg.EffectiveDate)); err != nil {
		return fmt.Errorf("standards: profile config effective date must use YYYY-MM-DD: %w", err)
	}
	values := append([]string{cfg.Edition, cfg.EffectiveDate, cfg.Jurisdiction}, cfg.Amendments...)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || strings.Contains(strings.ToLower(value), "not configured") {
			return fmt.Errorf("standards: profile config values must be non-empty and explicitly configured")
		}
	}
	return nil
}

func (p StandardProfile) Validate() error {
	if strings.TrimSpace(p.Standard) == "" ||
		strings.TrimSpace(p.Edition) == "" ||
		strings.TrimSpace(p.EffectiveDate) == "" ||
		strings.TrimSpace(p.Jurisdiction) == "" ||
		strings.TrimSpace(p.Scope) == "" ||
		len(p.Amendments) == 0 ||
		len(p.SupportedRequirements) == 0 ||
		len(p.Exclusions) == 0 {
		return fmt.Errorf("standards: profile must declare standard, edition, amendments, effective date, jurisdiction, scope, requirements, and exclusions")
	}

	seen := make(map[string]struct{}, len(p.SupportedRequirements)+len(p.UnimplementedRequirements))
	for _, amendment := range p.Amendments {
		if strings.TrimSpace(amendment) == "" {
			return fmt.Errorf("standards: profile amendments cannot be empty")
		}
	}
	for _, exclusion := range p.Exclusions {
		if strings.TrimSpace(exclusion) == "" {
			return fmt.Errorf("standards: profile exclusions cannot be empty")
		}
	}
	for _, requirement := range p.SupportedRequirements {
		if strings.TrimSpace(requirement.ID) == "" || strings.TrimSpace(requirement.Summary) == "" {
			return fmt.Errorf("standards: profile requirement ID and summary are required")
		}
		if _, exists := seen[requirement.ID]; exists {
			return fmt.Errorf("standards: duplicate profile requirement %q", requirement.ID)
		}
		seen[requirement.ID] = struct{}{}

		switch requirement.Status {
		case RequirementLimited, RequirementPartial, RequirementSupported:
			if strings.TrimSpace(requirement.Implementation) == "" || strings.TrimSpace(requirement.TestEvidence) == "" {
				return fmt.Errorf("standards: requirement %q needs implementation and test evidence", requirement.ID)
			}
		case RequirementNotStarted:
			if err := validateTrackingFields(requirement, false); err != nil {
				return err
			}
		case RequirementVerified:
			if strings.TrimSpace(requirement.Implementation) == "" ||
				strings.TrimSpace(requirement.TestEvidence) == "" ||
				strings.TrimSpace(requirement.ReviewerID) == "" ||
				!requirement.IndependentReviewer ||
				strings.TrimSpace(requirement.ReviewEvidence) == "" {
				return fmt.Errorf("standards: verified requirement %q needs implementation, test, independent reviewer, and review evidence", requirement.ID)
			}
			if _, err := time.Parse("2006-01-02", strings.TrimSpace(requirement.ReviewedAt)); err != nil {
				return fmt.Errorf("standards: verified requirement %q needs a review date in YYYY-MM-DD format", requirement.ID)
			}
			if !p.hasConfiguredScope() {
				return fmt.Errorf("standards: verified requirement %q needs a configured edition, amendments, effective date, and jurisdiction", requirement.ID)
			}
		case RequirementOutOfScope:
			if err := validateTrackingFields(requirement, true); err != nil {
				return err
			}
		case RequirementNotImplemented:
			return fmt.Errorf("standards: unimplemented requirement %q must be listed separately", requirement.ID)
		default:
			return fmt.Errorf("standards: requirement %q has unsupported status %q", requirement.ID, requirement.Status)
		}
	}
	for _, requirement := range p.UnimplementedRequirements {
		if strings.TrimSpace(requirement.ID) == "" || strings.TrimSpace(requirement.Summary) == "" {
			return fmt.Errorf("standards: unimplemented requirement ID and summary are required")
		}
		if _, exists := seen[requirement.ID]; exists {
			return fmt.Errorf("standards: duplicate profile requirement %q", requirement.ID)
		}
		seen[requirement.ID] = struct{}{}
		if requirement.Status != RequirementNotImplemented ||
			requirement.Implementation != "" || requirement.TestEvidence != "" ||
			requirement.ReviewerID != "" || requirement.IndependentReviewer || requirement.ReviewedAt != "" ||
			requirement.ReviewEvidence != "" || requirement.ApprovalEvidence != "" {
			return fmt.Errorf("standards: unimplemented requirement %q must have not_implemented status and no implementation evidence", requirement.ID)
		}
		if err := validateTrackingFields(requirement, false); err != nil {
			return err
		}
	}
	return nil
}

func validateTrackingFields(requirement StandardRequirement, needsApproval bool) error {
	if strings.TrimSpace(requirement.Owner) == "" ||
		strings.TrimSpace(requirement.Phase) == "" ||
		strings.TrimSpace(requirement.Reason) == "" {
		return fmt.Errorf("standards: requirement %q needs an owner, phase, and reason", requirement.ID)
	}
	if needsApproval && strings.TrimSpace(requirement.ApprovalEvidence) == "" {
		return fmt.Errorf("standards: out-of-scope requirement %q needs approval evidence", requirement.ID)
	}
	return nil
}

// IsConfigured reports whether the host has pinned an edition, amendments,
// effective date, and jurisdiction instead of leaving explicit placeholders.
func (p StandardProfile) IsConfigured() bool {
	if p.Validate() != nil {
		return false
	}
	return p.hasConfiguredScope()
}

func (p StandardProfile) hasConfiguredScope() bool {
	if strings.TrimSpace(p.Edition) == "" || strings.TrimSpace(p.EffectiveDate) == "" ||
		strings.TrimSpace(p.Jurisdiction) == "" || len(p.Amendments) == 0 {
		return false
	}
	if _, err := time.Parse("2006-01-02", p.EffectiveDate); err != nil {
		return false
	}
	values := []string{p.Edition, p.EffectiveDate, p.Jurisdiction}
	values = append(values, p.Amendments...)
	for _, value := range values {
		if strings.TrimSpace(value) == "" || strings.Contains(strings.ToLower(value), "not configured") {
			return false
		}
	}
	return true
}

// WorkflowDescriptor describes a bounded use case without asserting that it
// posts accounting entries. Posting must be an explicit workflow backed by
// application capabilities and a real journal mapping.
type WorkflowDescriptor struct {
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	Summary                string              `json:"summary"`
	Inputs                 []string            `json:"inputs"`
	Steps                  []string            `json:"steps"`
	Outputs                []string            `json:"outputs"`
	RequirementIDs         []string            `json:"requirement_ids"`
	RequiredCapabilities   []Capability        `json:"required_capabilities,omitempty"`
	ApplicationContract    ApplicationContract `json:"application_contract,omitempty"`
	RequiresJournalMapping bool                `json:"requires_journal_mapping"`
	ProducesJournalEntries bool                `json:"produces_journal_entries"`
}

func (w WorkflowDescriptor) Validate(profile StandardProfile) error {
	if strings.TrimSpace(w.ID) == "" || strings.TrimSpace(w.Name) == "" ||
		strings.TrimSpace(w.Summary) == "" || len(w.Inputs) == 0 ||
		len(w.Steps) == 0 || len(w.Outputs) == 0 || len(w.RequirementIDs) == 0 {
		return fmt.Errorf("standards: workflow must declare ID, name, summary, inputs, steps, outputs, and requirements")
	}
	for _, values := range [][]string{w.Inputs, w.Steps, w.Outputs, w.RequirementIDs} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("standards: workflow %q contains an empty input, step, output, or requirement", w.ID)
			}
		}
	}
	if w.ProducesJournalEntries &&
		(w.ApplicationContract != ApplicationLedgerService ||
			!containsCapability(w.RequiredCapabilities, CapLedgerPosting) ||
			!w.RequiresJournalMapping) {
		return fmt.Errorf("standards: posting workflow %q requires the application contract, ledger-posting capability, and configured journal mapping", w.ID)
	}

	requirements := make(map[string]struct{}, len(profile.SupportedRequirements))
	for _, requirement := range profile.SupportedRequirements {
		requirements[requirement.ID] = struct{}{}
	}
	for _, requirementID := range w.RequirementIDs {
		if _, ok := requirements[requirementID]; !ok {
			return fmt.Errorf("standards: workflow %q references unknown requirement %q", w.ID, requirementID)
		}
	}
	return nil
}

func containsCapability(capabilities []Capability, wanted Capability) bool {
	for _, capability := range capabilities {
		if capability == wanted {
			return true
		}
	}
	return false
}

// Requirement describes a dependency of a module on another module.
type Requirement struct {
	// ID is the target module's machine-readable identifier.
	ID ModuleID `json:"id"`
	// MinVersion is the minimum acceptable SemVer version string (e.g. "1.0.0").
	MinVersion string `json:"min_version,omitempty"`
	// Optional indicates whether the dependency is optional.
	Optional bool `json:"optional,omitempty"`
}

// ModuleDescriptor provides metadata for module discovery, version negotiation,
// dependency resolution, and capability exposure.
type ModuleDescriptor struct {
	// ID is the unique machine-readable identifier.
	ID ModuleID `json:"id"`
	// Name is the human-readable display name.
	Name string `json:"name"`
	// Version is the SemVer version of the module.
	Version string `json:"version"`
	// Requires lists the modules required by this module.
	Requires []Requirement `json:"requires,omitempty"`
	// Provides lists the capabilities exported by this module.
	Provides []Capability `json:"provides,omitempty"`
	// Compatibility specifies engine compatibility constraints (e.g. ">=1.0.0").
	Compatibility string `json:"compatibility,omitempty"`
	// Description summarizes the purpose and scope of the module.
	Description string `json:"description,omitempty"`
	// Profile is the standards edition, jurisdiction, and supported-scope declaration.
	Profile *StandardProfile `json:"profile,omitempty"`
	// Workflows lists bounded use cases exposed by the module.
	Workflows []WorkflowDescriptor `json:"workflows,omitempty"`
}

// DescribedModule is an optional interface implemented by modules that declare
// rich metadata via ModuleDescriptor.
type DescribedModule interface {
	StandardModule
	Descriptor() ModuleDescriptor
}
