package ifrs15

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/standards"
	"github.com/shopspring/decimal"
)

func TestIFRS15EnterpriseCapabilities(t *testing.T) {
	pa, err := EvaluatePrincipalVsAgent(PrincipalAgentInput{
		ContractID:                     uuid.New(),
		ControlsBeforeTransferEvidence: PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "control-analysis-1"},
		PrimaryResponsibilityEvidence:  PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "fulfillment-analysis-1"},
		InventoryRiskEvidence:          PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "inventory-analysis-1"},
		PricingDiscretionEvidence:      PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "pricing-analysis-1"},
		HostDeterminedRole:             RoleAgent, DeterminationRationale: "The supplier controls the specified service before transfer.",
		AssessmentSource: "contract review", AssessmentEffectiveDate: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		GrossConsideration: decimal.NewFromInt(1000), SupplierCost: decimal.NewFromInt(850), Currency: "USD",
		AssessmentRef: "PA-2026-01",
	})
	if err != nil || pa.Role != RoleAgent || !pa.RecognizedRevenue.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("principal vs agent = %+v, %v", pa, err)
	}

	ip, err := EvaluateIPLicense(IPLicenseInput{
		ContractID:       uuid.New(),
		LicenseType:      IPLicenseRightToAccess,
		FixedFee:         decimal.NewFromInt(5000),
		SalesUsageBase:   decimal.NewFromInt(20000),
		RoyaltyRate:      decimal.RequireFromString("0.05"),
		SalesOccurred:    true,
		Currency:         "USD",
		AssessmentSource: "license review", AssessmentRef: "IP-2026-01",
		AssessmentEffectiveDate: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
		ProgressToDate:          decimal.NewFromInt(100), ProgressEvidenceReference: "progress-2026-Q1",
		PerformanceSatisfactionDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PerformanceEvidenceReference: "license-access-start",
		PeriodStart:                  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:                    time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
		SalesDate:                    time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), SalesEvidenceReference: "sales-report-2026-Q1",
	})
	if err != nil || ip.RecognitionPattern != "over_time" || !ip.TotalRevenue.Equal(decimal.NewFromInt(6000)) {
		t.Fatalf("IP license = %+v, %v", ip, err)
	}

	if err := (ControlTransferInput{
		ContractID:         uuid.New(),
		ObligationID:       uuid.New(),
		SatisfactionDate:   time.Now().UTC(),
		ProgressPercentage: decimal.NewFromInt(75),
		HostEvidenceRef:    "MILESTONE-3",
		MeasurementMethod:  "output_milestone",
	}).Validate(); err != nil {
		t.Fatalf("ControlTransferInput validate: %v", err)
	}

	futureSale := IPLicenseInput{
		ContractID: uuid.New(), LicenseType: IPLicenseRightToUse, Currency: "USD",
		FixedFee: decimal.NewFromInt(100), SalesUsageBase: decimal.NewFromInt(100), RoyaltyRate: decimal.RequireFromString("0.1"),
		AssessmentSource: "license review", AssessmentRef: "IP-future-sale",
		AssessmentEffectiveDate:     time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
		PerformanceSatisfactionDate: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), PerformanceEvidenceReference: "transfer-ref",
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), PeriodEnd: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
		SalesOccurred: false,
	}
	if _, err := EvaluateIPLicense(futureSale); err == nil {
		t.Fatal("future sale amount was accepted without occurrence evidence")
	}
	untransferredLicense := futureSale
	untransferredLicense.SalesUsageBase = decimal.Zero
	untransferredLicense.SalesOccurred = false
	untransferredLicense.SalesDate = time.Time{}
	untransferredLicense.SalesEvidenceReference = ""
	untransferredLicense.PerformanceSatisfactionDate = time.Time{}
	untransferredLicense.PerformanceEvidenceReference = ""
	deferred, err := EvaluateIPLicense(untransferredLicense)
	if err != nil || !deferred.FixedRevenue.IsZero() || !deferred.RoyaltyRevenue.IsZero() {
		t.Fatalf("untransferred right-to-use license recognized revenue: %+v, %v", deferred, err)
	}

	mod := NewModule(WithStandardProfile(standards.StandardProfileConfig{
		Edition:       "IFRS 15 (2024)",
		Amendments:    []string{"Clarifications to IFRS 15"},
		EffectiveDate: "2026-01-01",
		Jurisdiction:  "UK-IFRS",
	}))
	desc := mod.Descriptor()
	if desc.Profile.Jurisdiction != "UK-IFRS" || desc.Profile.Edition != "IFRS 15 (2024)" {
		t.Fatalf("unexpected profile config: %+v", desc.Profile)
	}
	if err := desc.Profile.Validate(); err != nil {
		t.Fatalf("profile validate: %v", err)
	}
}

func TestPrincipalAgentHostAssessmentRetainsConflictingIndicators(t *testing.T) {
	assessmentDate := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	input := PrincipalAgentInput{
		ContractID:                     uuid.New(),
		ControlsBeforeTransferEvidence: PrincipalAgentIndicatorEvidence{Applies: true, EvidenceReference: "control-ref"},
		PrimaryResponsibilityEvidence:  PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "primary-ref"},
		InventoryRiskEvidence:          PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "inventory-ref"},
		PricingDiscretionEvidence:      PrincipalAgentIndicatorEvidence{Applies: false, EvidenceReference: "pricing-ref"},
		HostDeterminedRole:             RoleAgent, DeterminationRationale: "Contract clauses and fulfillment evidence resolve the mixed indicators.",
		AssessmentSource: "legal and accounting review", AssessmentRef: "PA-2026-04", AssessmentEffectiveDate: assessmentDate,
		GrossConsideration: decimal.NewFromInt(200), SupplierCost: decimal.NewFromInt(170), Currency: "USD",
	}
	result, err := EvaluatePrincipalVsAgent(input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Role != RoleAgent || !result.RecognizedRevenue.Equal(decimal.NewFromInt(30)) ||
		result.AssessmentRef != input.AssessmentRef || !result.EffectiveDate.Equal(assessmentDate) {
		t.Fatalf("host assessment or evidence not preserved: %+v", result)
	}
	input.ControlsBeforeTransferEvidence.EvidenceReference = ""
	if _, err := EvaluatePrincipalVsAgent(input); err == nil {
		t.Fatal("missing indicator evidence was accepted")
	}
}

func TestIPLicenseLifecycleCancellationAndReassessment(t *testing.T) {
	assessmentDate := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	input := IPLicenseInput{
		ContractID: uuid.New(), LicenseType: IPLicenseRightToAccess, Currency: "USD",
		FixedFee: decimal.NewFromInt(5000), SalesUsageBase: decimal.NewFromInt(20000),
		RoyaltyRate: decimal.RequireFromString("0.05"), SalesOccurred: true,
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   assessmentDate, AssessmentSource: "license sales report", AssessmentRef: "license-q1-v1",
		AssessmentEffectiveDate: assessmentDate, ProgressToDate: decimal.NewFromInt(50),
		ProgressEvidenceReference:    "progress-q1-v1",
		PerformanceSatisfactionDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PerformanceEvidenceReference: "access-start", SalesDate: time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC),
		SalesEvidenceReference: "sales-q1-v1",
	}
	started, err := StartIPLicenseLifecycle(input)
	if err != nil || !started.TotalRevenueChange.Equal(decimal.NewFromInt(3500)) {
		t.Fatalf("start IP lifecycle = %+v, err=%v", started, err)
	}
	revised := input
	revised.AssessmentEffectiveDate = time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	revised.AssessmentRef = "license-q1-v2"
	revised.SalesUsageBase = decimal.NewFromInt(25000)
	revised.ProgressToDate = decimal.NewFromInt(60)
	revised.ProgressEvidenceReference = "progress-q1-v2"
	revised.SalesEvidenceReference = "sales-q1-v2"
	change, err := started.Lifecycle.ReassessIPLicense(revised)
	if err != nil || !change.FixedRevenueChange.Equal(decimal.NewFromInt(500)) ||
		!change.RoyaltyChange.Equal(decimal.NewFromInt(250)) || !change.TotalRevenueChange.Equal(decimal.NewFromInt(750)) ||
		len(change.Lifecycle.Assessments) != 2 {
		t.Fatalf("IP license reassessment = %+v, err=%v", change, err)
	}
	canceled, err := change.Lifecycle.CancelIPLicense(
		time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), "approved termination", "termination-2026-05", "license ended",
	)
	if err != nil || canceled.Cancellation == nil || canceled.Cancellation.EvidenceRef != "termination-2026-05" {
		t.Fatalf("IP license cancellation = %+v, err=%v", canceled.Cancellation, err)
	}
	future := revised
	future.PeriodStart = time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	future.PeriodEnd = time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	future.AssessmentEffectiveDate = future.PeriodEnd
	future.AssessmentRef = "license-q2"
	if _, err := canceled.ReassessIPLicense(future); !errors.Is(err, ErrIPLicenseCanceled) {
		t.Fatalf("post-cancellation reassessment error = %v", err)
	}
	afterCancellationRevision := revised
	afterCancellationRevision.AssessmentEffectiveDate = time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)
	if _, err := canceled.ReassessIPLicense(afterCancellationRevision); !errors.Is(err, ErrIPLicenseCanceled) {
		t.Fatalf("post-cancellation revision error = %v", err)
	}
}
