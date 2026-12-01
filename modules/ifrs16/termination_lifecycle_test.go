package ifrs16

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestEvaluateLeaseTerminationValidatesEvidenceAndBuildsBalancedEntry(t *testing.T) {
	contract := testContract(t)
	assessment := LeaseTerminationAssessment{
		LeaseReference: contract.Reference, TerminationReference: "terminate-2026-03",
		EffectiveDate: date(2026, 3, 31), AssessmentDate: date(2026, 3, 30),
		Source: "legal termination review", EvidenceReference: "termination-agreement-17",
		Rationale: "The host confirmed that the lease ended and the asset was returned.",
	}
	result, err := EvaluateLeaseTermination(
		contract, assessment, money(t, "100", "USD"), money(t, "80", "USD"), money(t, "5", "USD"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !result.TerminationGainLoss.Equal(money(t, "15", "USD")) ||
		result.AssessmentEvidenceRef != "termination-agreement-17" {
		t.Fatalf("termination result = %+v", result)
	}
	entry, err := BuildTerminationEntry(result, testAccounts(), uuid.New(), uuid.New(), "tester")
	if err != nil {
		t.Fatal(err)
	}
	assertBalanced(t, entry)
	if !strings.Contains(entry.Description, assessment.TerminationReference) {
		t.Fatalf("termination posting identity omitted reference: %q", entry.Description)
	}

	assessment.AssessmentDate = assessment.EffectiveDate.AddDate(0, 0, 1)
	if _, err := EvaluateLeaseTermination(
		contract, assessment, money(t, "100", "USD"), money(t, "80", "USD"), money(t, "5", "USD"),
	); !errors.Is(err, ErrInvalidTerminationEvidence) {
		t.Fatalf("future termination assessment error = %v", err)
	}
}
