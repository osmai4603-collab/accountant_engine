package reporting

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	posting "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
)

func covR2DimensionEntry(t *testing.T, fixture covFixture, index int) posting.JournalEntry {
	t.Helper()
	entry := covEntry(t, fixture.companyID, fixture.start.AddDate(0, 0, index+1),
		covLine(t, fixture.companyID, fixture.ids["cash"], "10", "0", "USD"),
		covLine(t, fixture.companyID, fixture.ids["revenue"], "0", "10", "USD"))
	return entry
}

func TestCoverageR2DimensionProfitAndLossBranches(t *testing.T) {
	fixture := covFixtureWithBase(t)
	engine := NewEngine(fixture.repo)

	fixture.repo.listAccountsErr = errors.New("accounts offline")
	if _, err := engine.GenerateDimensionProfitAndLoss(fixture.start, fixture.end, "USD"); !errors.Is(err, fixture.repo.listAccountsErr) {
		t.Fatalf("accounts error = %v", err)
	}
	fixture.repo.listAccountsErr = nil

	fixture.repo.listPostedErr = errors.New("entries offline")
	if _, err := engine.GenerateDimensionProfitAndLoss(fixture.start, fixture.end, "USD"); !errors.Is(err, fixture.repo.listPostedErr) {
		t.Fatalf("entries error = %v", err)
	}
	fixture.repo.listPostedErr = nil

	missingRepo := covFixtureWithBase(t)
	missingEntry := covR2DimensionEntry(t, missingRepo, 1)
	missingEntry.Lines[1].AccountID = uuid.New()
	missingRepo.repo.entries = append(missingRepo.repo.entries, missingEntry)
	if _, err := NewEngine(missingRepo.repo).GenerateDimensionProfitAndLoss(
		missingRepo.start, missingRepo.end, "USD"); !errors.Is(err, ErrDimensionAccountNotFound) {
		t.Fatalf("unknown account error = %v", err)
	}

	rateFixture := covFixtureWithBase(t)
	rateEntry := covR2DimensionEntry(t, rateFixture, 1)
	eur := covMoney(t, "10", "EUR")
	zero := covMoney(t, "0", "EUR")
	rateEntry.Lines[1].Debit, rateEntry.Lines[1].Credit = zero, zero
	rateEntry.Lines[1].FunctionalDebit, rateEntry.Lines[1].FunctionalCredit = zero, eur
	rateEntry.Lines[1].TransactionAmount, rateEntry.Lines[1].TransactionCurrency = eur, "EUR"
	rateFixture.repo.entries = append(rateFixture.repo.entries, rateEntry)
	if _, err := NewEngine(rateFixture.repo).GenerateDimensionProfitAndLoss(
		rateFixture.start, rateFixture.end, "USD"); err == nil {
		t.Fatal("expected dimension translation error")
	}

	sharedCostCenter, sharedProject, sharedSegment := uuid.New(), uuid.New(), uuid.New()
	dimensions := []struct {
		costCenter uuid.UUID
		project    uuid.UUID
		segment    uuid.UUID
		business   uuid.UUID
	}{
		{uuid.New(), uuid.New(), uuid.New(), uuid.New()},
		{uuid.New(), uuid.New(), uuid.New(), uuid.New()},
		{sharedCostCenter, uuid.New(), uuid.New(), uuid.New()},
		{sharedCostCenter, sharedProject, uuid.New(), uuid.New()},
		{sharedCostCenter, sharedProject, sharedSegment, uuid.New()},
	}
	dimensionFixture := covFixtureWithBase(t)
	for i, dimension := range dimensions {
		entry := covR2DimensionEntry(t, dimensionFixture, i)
		line := entry.Lines[1]
		line.CostCenterID = &dimension.costCenter
		line.ProjectID = &dimension.project
		line.SegmentID = &dimension.segment
		line.BusinessUnitID = &dimension.business
		entry.Lines[1] = line
		dimensionFixture.repo.entries = append(dimensionFixture.repo.entries, entry)
	}
	report, err := NewEngine(dimensionFixture.repo).GenerateDimensionProfitAndLoss(
		dimensionFixture.start, dimensionFixture.end, "USD")
	if err != nil || len(report.Lines) < 5 {
		t.Fatalf("dimension report = %d lines, %v", len(report.Lines), err)
	}
}
