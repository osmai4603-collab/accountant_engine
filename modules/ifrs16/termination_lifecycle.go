package ifrs16

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
)

var ErrInvalidTerminationEvidence = errors.New("invalid host-evidenced lease termination")

type LeaseTerminationAssessment struct {
	LeaseReference       string
	TerminationReference string
	EffectiveDate        time.Time
	AssessmentDate       time.Time
	Source               string
	EvidenceReference    string
	Rationale            string
}

// EvaluateLeaseTermination validates the host's decision and evidence before
// measuring a full lease termination from the carrying balances and settlement.
func EvaluateLeaseTermination(
	contract LeaseContract,
	assessment LeaseTerminationAssessment,
	liabilityCarrying, rouCarrying, settlement types.Money,
) (TerminationResult, error) {
	if strings.TrimSpace(contract.Reference) == "" || strings.TrimSpace(assessment.LeaseReference) != contract.Reference ||
		strings.TrimSpace(assessment.TerminationReference) == "" || assessment.EffectiveDate.IsZero() ||
		assessment.EffectiveDate.Before(contract.CommencementDate) || assessment.AssessmentDate.IsZero() ||
		assessment.AssessmentDate.After(assessment.EffectiveDate) || strings.TrimSpace(assessment.Source) == "" ||
		strings.TrimSpace(assessment.EvidenceReference) == "" || strings.TrimSpace(assessment.Rationale) == "" {
		return TerminationResult{}, ErrInvalidTerminationEvidence
	}
	result, err := contract.EarlyTerminate(assessment.EffectiveDate, liabilityCarrying, rouCarrying, settlement)
	if err != nil {
		return TerminationResult{}, fmt.Errorf("%w: %v", ErrInvalidTerminationEvidence, err)
	}
	result.TerminationReference = strings.TrimSpace(assessment.TerminationReference)
	result.AssessmentDate = assessment.AssessmentDate.UTC()
	result.AssessmentSource = strings.TrimSpace(assessment.Source)
	result.AssessmentEvidenceRef = strings.TrimSpace(assessment.EvidenceReference)
	result.DecisionRationale = strings.TrimSpace(assessment.Rationale)
	return result, nil
}
