package reporting

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/osmai4603-collab/accountant_engine/internal/orbitals/subledgers"
)

type covR2AssetsErrRepo struct {
	*covFullRepo
	err error
}

func (r *covR2AssetsErrRepo) ListFixedAssets(context.Context) ([]subledgers.FixedAsset, error) {
	return nil, r.err
}

type covR2OpenLinesErrRepo struct {
	*covFullRepo
	err error
}

func (r *covR2OpenLinesErrRepo) ListOpenLines(context.Context, string) ([]subledgers.OpenLine, error) {
	return nil, r.err
}

func TestCoverageR2BundleGenerateErrorBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)

	accountsFixture := covFixtureWithBase(t)
	accountsRepo := &covR2StateRepo{covFullRepo: accountsFixture.repo}
	accountsRepo.listAccountsErr = errors.New("accounts offline")
	if _, err := NewBundleEngine(accountsRepo).Generate(fixture.start, fixture.end, "USD"); err == nil ||
		!strings.Contains(err.Error(), "generate balance sheet") {
		t.Fatalf("balance sheet bundle error = %v", err)
	}

	assetsRepo := &covR2AssetsErrRepo{covFullRepo: fixture.repo, err: errors.New("assets offline")}
	if _, err := NewBundleEngine(assetsRepo).Generate(fixture.start, fixture.end, "USD"); err == nil ||
		!strings.Contains(err.Error(), "generate PPE roll-forward") {
		t.Fatalf("PPE bundle error = %v", err)
	}

	linesRepo := &covR2OpenLinesErrRepo{covFullRepo: fixture.repo, err: errors.New("open lines offline")}
	if _, err := NewBundleEngine(linesRepo).Generate(fixture.start, fixture.end, "USD"); err == nil ||
		!strings.Contains(err.Error(), "generate aged receivables") {
		t.Fatalf("receivables bundle error = %v", err)
	}
}
