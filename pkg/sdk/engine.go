package sdk

import (
	"context"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/reporting"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	publicconsolidation "github.com/osmai4603-collab/accountant_engine/pkg/spi/consolidation"
	publicreconciliation "github.com/osmai4603-collab/accountant_engine/pkg/spi/reconciliation"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/standards"
	publicsubledger "github.com/osmai4603-collab/accountant_engine/pkg/spi/subledger"
)

// Engine is the primary entry point to the embeddable accounting engine.
// All capabilities are exposed through dedicated services without network protocols.
type Engine interface {
	Ledger() LedgerService
	Reporting() ReportingService
	Governance() GovernanceService
	Events() EventIngestionService
	Standards() StandardsService
	Scheduler() standards.SchedulerPort
	Close() error
	CloseWithContext(ctx context.Context) error
}

type StandardsService interface {
	Registry() *standards.Registry
	Diagnostics() standards.EngineDiagnostics
	HasCapability(cap standards.Capability) bool
	Scheduler() standards.SchedulerPort
}

type LedgerService interface {
	PostEntry(ctx context.Context, entry journal.JournalEntry) (journal.JournalEntry, error)
	GetEntry(ctx context.Context, companyID types.CompanyID, entryID types.JournalEntryID) (journal.JournalEntry, error)
	ReverseEntry(ctx context.Context, companyID types.CompanyID, entryID types.JournalEntryID, reason string) (journal.JournalEntry, error)
}

type ReportingService interface {
	GetTrialBalance(ctx context.Context, companyID types.CompanyID, asOf time.Time, currency string) (reporting.TrialBalance, error)
	GetBalanceSheet(ctx context.Context, companyID types.CompanyID, asOf time.Time, currency string) (reporting.BalanceSheetReport, error)
	GetIncomeStatement(ctx context.Context, companyID types.CompanyID, start, end time.Time, currency string) (reporting.IncomeStatementReport, error)
	GetGeneralLedger(ctx context.Context, companyID types.CompanyID, accountID types.AccountID, start, end time.Time) (reporting.GeneralLedgerReport, error)
	GetCashFlow(ctx context.Context, request reporting.CashFlowRequest) (reporting.CashFlowStatementReport, error)
	GetDisclosures(ctx context.Context, query reporting.DisclosureQuery) ([]reporting.StructuredDisclosure, error)
}

type GovernanceService interface {
	RecordAuditLog(ctx context.Context, eventID string, details map[string]any) error
	GetApprovalFingerprint(ctx context.Context, entryID types.JournalEntryID) (string, error)
}

// EventStatusQuery identifies one durable event ingestion record. The tuple
// (CompanyID, SourceSystem, IdempotencyKey) is the same identity ProcessEvent
// uses, and LedgerID narrows the lookup to a ledger-scoped record when the
// event was processed with an explicit ledger.
type EventStatusQuery struct {
	CompanyID      types.CompanyID
	SourceSystem   string
	IdempotencyKey string
	LedgerID       string
}

// EventStatus is the read-only projection of a durable event ingestion record.
// It lets hosts inspect replay state without reaching into the storage ports.
type EventStatus struct {
	CompanyID          types.CompanyID
	SourceSystem       string
	IdempotencyKey     string
	EventType          string
	Status             string
	FailureClass       string
	FailureReason      string
	EntryID            types.JournalEntryID
	PayloadHash        string
	PayloadHashVersion string
}

type EventIngestionService interface {
	ProcessEvent(ctx context.Context, event events.AccountingEvent) (journal.JournalEntry, error)
	GetEventStatus(ctx context.Context, query EventStatusQuery) (EventStatus, error)
}

// YearEndClosing retrieves the optional atomic year-end closing capability.
func YearEndClosing(engine Engine) (publicapplication.YearEndClosingService, error) {
	provider, ok := engine.(interface {
		YearEndClosing() publicapplication.YearEndClosingService
	})
	if !ok || provider.YearEndClosing() == nil {
		return nil, types.ErrCapabilityNotImplemented
	}
	return provider.YearEndClosing(), nil
}

// DraftCancellation retrieves the optional draft cancellation capability.
func DraftCancellation(engine Engine) (publicapplication.DraftCancellationService, error) {
	provider, ok := engine.(interface {
		DraftCancellation() publicapplication.DraftCancellationService
	})
	if !ok || provider.DraftCancellation() == nil {
		return nil, types.ErrCapabilityNotImplemented
	}
	return provider.DraftCancellation(), nil
}

// SubledgerARAP retrieves the optional AR/AP use-case service from an engine.
// It returns ErrCapabilityNotImplemented when the capability was not enabled.
func SubledgerARAP(engine Engine) (publicsubledger.ARAPService, error) {
	provider, ok := engine.(interface {
		SubledgerARAP() publicsubledger.ARAPService
	})
	if !ok || provider.SubledgerARAP() == nil {
		return nil, types.ErrCapabilityNotImplemented
	}
	return provider.SubledgerARAP(), nil
}

// Consolidation retrieves the group consolidation service from an engine.
func Consolidation(engine Engine) (publicconsolidation.Service, error) {
	provider, ok := engine.(interface {
		Consolidation() publicconsolidation.Service
	})
	if !ok || provider.Consolidation() == nil {
		return nil, types.ErrCapabilityNotImplemented
	}
	return provider.Consolidation(), nil
}

// Reconciliation retrieves the reconciliation service from an engine.
func Reconciliation(engine Engine) (publicreconciliation.Service, error) {
	provider, ok := engine.(interface {
		Reconciliation() publicreconciliation.Service
	})
	if !ok || provider.Reconciliation() == nil {
		return nil, types.ErrCapabilityNotImplemented
	}
	return provider.Reconciliation(), nil
}
