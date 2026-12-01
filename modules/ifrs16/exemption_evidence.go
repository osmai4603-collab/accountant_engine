package ifrs16

import (
	"errors"
	"strings"
	"time"

	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
)

var ErrInvalidExemptionElectionEvidence = errors.New("invalid host-evidenced lease exemption election")

type ExemptionElectionScope string

const (
	ExemptionElectionPerAssetClass ExemptionElectionScope = "asset_class"
	ExemptionElectionPerLease      ExemptionElectionScope = "lease"
)

// ExemptionElectionEvidence records the host's policy election for the
// appropriate IFRS 16 scope. Short-term elections are recorded by asset class;
// low-value elections are recorded lease by lease.
type ExemptionElectionEvidence struct {
	Exemption      LeaseExemption         `json:"exemption"`
	Scope          ExemptionElectionScope `json:"scope"`
	ScopeReference string                 `json:"scope_reference"`
	Source         string                 `json:"source"`
	Reference      string                 `json:"reference"`
	Rationale      string                 `json:"rationale"`
	AssessmentDate time.Time              `json:"assessment_date"`
}

// NewExemptibleLeaseWithElectionEvidence validates mechanical eligibility and
// stores evidence of the host's policy election at the applicable election
// scope. The host remains responsible for the policy choice and asset grouping.
func NewExemptibleLeaseWithElectionEvidence(
	commencementDate time.Time,
	payments []LeasePayment,
	exemption LeaseExemption,
	leaseTermMonths int,
	purchaseOption bool,
	assetFairValue, lowValueThreshold types.Money,
	evidence ExemptionElectionEvidence,
) (ExemptibleLease, error) {
	if evidence.Exemption != exemption || evidence.AssessmentDate.IsZero() ||
		evidence.AssessmentDate.After(commencementDate) ||
		strings.TrimSpace(evidence.ScopeReference) == "" || strings.TrimSpace(evidence.Source) == "" ||
		strings.TrimSpace(evidence.Reference) == "" || strings.TrimSpace(evidence.Rationale) == "" {
		return ExemptibleLease{}, ErrInvalidExemptionElectionEvidence
	}
	switch exemption {
	case ShortTermExemption:
		if evidence.Scope != ExemptionElectionPerAssetClass {
			return ExemptibleLease{}, ErrInvalidExemptionElectionEvidence
		}
	case LowValueExemption:
		if evidence.Scope != ExemptionElectionPerLease {
			return ExemptibleLease{}, ErrInvalidExemptionElectionEvidence
		}
	default:
		return ExemptibleLease{}, ErrInvalidExemptionElectionEvidence
	}
	lease, err := NewExemptibleLease(
		commencementDate, payments, exemption, leaseTermMonths, purchaseOption, assetFairValue, lowValueThreshold,
	)
	if err != nil {
		return ExemptibleLease{}, err
	}
	evidence.ScopeReference = strings.TrimSpace(evidence.ScopeReference)
	evidence.Source = strings.TrimSpace(evidence.Source)
	evidence.Reference = strings.TrimSpace(evidence.Reference)
	evidence.Rationale = strings.TrimSpace(evidence.Rationale)
	evidence.AssessmentDate = evidence.AssessmentDate.UTC()
	lease.ElectionEvidence = &evidence
	return lease, nil
}
