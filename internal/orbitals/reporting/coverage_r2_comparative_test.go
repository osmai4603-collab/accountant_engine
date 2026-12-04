package reporting

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/osmai4603-collab/accountant_engine/internal/kernel/masterdata"
)

type covR2ComparativeStageRepo struct {
	*covFullRepo
	accountCall     int
	failAccountCall int
}

func (r *covR2ComparativeStageRepo) ListAccounts(ctx context.Context) ([]masterdata.Account, error) {
	r.accountCall++
	if r.failAccountCall == r.accountCall {
		return nil, errors.New("comparative stage failure")
	}
	return r.covFullRepo.ListAccounts(ctx)
}

func TestCoverageR2ComparativeBundleBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	priorStart := fixture.start.AddDate(-1, 0, 0)
	priorEnd := fixture.end.AddDate(-1, 0, 0)

	if _, err := generateComparativeBundle(
		fixture.repo, fixture.repo, fixture.end, fixture.start, priorStart, priorEnd, "USD", nil,
	); !errors.Is(err, ErrInvalidComparativePeriods) {
		t.Fatalf("invalid periods error = %v", err)
	}

	for _, tc := range []struct {
		failCall int
		want     string
	}{
		{1, "generate current balance sheet"},
		{5, "generate comparative balance sheet"},
		{9, "generate current income statement"},
		{11, "generate comparative income statement"},
		{13, "generate current cash flow"},
		{29, "generate current equity statement"},
		{47, "generate segment disclosures"},
	} {
		stageRepo := &covR2ComparativeStageRepo{
			covFullRepo:     fixture.repo,
			failAccountCall: tc.failCall,
		}
		_, err := generateComparativeBundle(
			stageRepo, stageRepo, fixture.start, fixture.end, priorStart, priorEnd, "USD", nil,
		)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("stage %d error = %v; want %q", tc.failCall, err, tc.want)
		}
	}

	_, err := generateComparativeBundle(
		fixture.repo, fixture.repo, fixture.start, fixture.end, priorStart, priorEnd, "USD",
		[]NoteDisclosure{{Code: " ", Title: "Note", Currency: "USD"}},
	)
	if err == nil || !strings.Contains(err.Error(), "invalid or mismatched financial statement note") {
		t.Fatalf("invalid notes error = %v", err)
	}
}
