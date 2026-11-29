package consolidation

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestNewUnitAndConsolidate(t *testing.T) {
	u := NewUnit(&testRates{values: map[RateClass]decimal.Decimal{}})
	if u == nil || u.engine == nil {
		t.Fatal("NewUnit returned uninitialized unit")
	}
	u = NewUnit(nil)
	group, tbs := basicFixture()
	res, err := u.Consolidate(group, tbs)
	if err != nil {
		t.Fatalf("Consolidate: %v", err)
	}
	if !res.Totals.Balanced {
		t.Fatalf("expected balanced result: %+v", res.Totals)
	}

	var nilUnit *Unit
	if _, err := nilUnit.Consolidate(group, tbs); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil unit error = %v, want ErrInvalidInput", err)
	}
	empty := &Unit{}
	if _, err := empty.Consolidate(group, tbs); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty unit error = %v, want ErrInvalidInput", err)
	}

	badGroup, badTBs := basicFixture()
	badGroup.ReportingCurrency = "ZZZ"
	if _, err := u.Consolidate(badGroup, badTBs); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad group delegated error = %v, want ErrInvalidInput", err)
	}
}
