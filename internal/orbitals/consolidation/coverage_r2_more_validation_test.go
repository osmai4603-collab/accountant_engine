package consolidation

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestR2ValidateGroupAndRulesBranches(t *testing.T) {
	validGroup, validTBs := basicFixture()

	t.Run("missing group id", func(t *testing.T) {
		g, tbs := basicFixture()
		g.ID = ""
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("missing policy identifiers", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Policies.ControlPolicyID = ""
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrMissingConsolidationPolicy) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("invalid elimination scope enum", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Policies.EliminationScope = PolicyScope("bogus")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrMissingConsolidationPolicy) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("invalid reporting currency", func(t *testing.T) {
		g, tbs := basicFixture()
		g.ReportingCurrency = "US"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("invalid reporting period", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Period.StartDate = g.Period.EndDate.AddDate(0, 0, 1)
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("entity not uuid", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Entities[0].ID = "not-uuid"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("duplicate entity", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Entities = append(g.Entities, g.Entities[0])
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("parent not in group", func(t *testing.T) {
		g, tbs := basicFixture()
		g.ParentEntityID = "00000000-0000-4000-8000-000000000099"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb count mismatch", func(t *testing.T) {
		g, tbs := basicFixture()
		_, err := NewEngine(nil).Consolidate(g, tbs[:1])
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("duplicate group account", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Accounts = append(g.Accounts, g.Accounts[0])
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("invalid group account type", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Accounts[0].Type = AccountType("bogus")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("mapping unknown entity", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Mappings[0].EntityID = "00000000-0000-4000-8000-000000000099"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("mapping unknown group account", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Mappings[0].GroupAccountID = "missing"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("mapping invalid rate class", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Mappings[0].RateClass = RateClass("bogus")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("historical mapping missing date", func(t *testing.T) {
		g, tbs := basicFixture()
		for i := range g.Mappings {
			if g.Mappings[i].RateClass == RateHistorical {
				g.Mappings[i].HistoricalDate = time.Time{}
			}
		}
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("duplicate mapping", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Mappings = append(g.Mappings, g.Mappings[0])
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("unknown tb entity", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].EntityID = "00000000-0000-4000-8000-000000000099"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb currency mismatch", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].Currency = "EUR"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb period mismatch", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].StartDate = g.Period.StartDate.AddDate(0, 0, 1)
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb no lines", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].Lines = nil
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb invalid ending balance", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].Lines[0].EndingDebit = dec("-1")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("tb duplicate account", func(t *testing.T) {
		g, tbs := basicFixture()
		tbs[0].Lines = append(tbs[0].Lines, tbs[0].Lines[0])
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})

	// ownership/chain validation
	t.Run("ownership missing control evidence", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].ControlEvidenceReference = " "
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrMissingConsolidationPolicy) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership self link", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].ParentEntityID = g.Ownerships[0].SubsidiaryEntityID
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership unknown parent", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].ParentEntityID = "00000000-0000-4000-8000-000000000099"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership duplicate subsidiary", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships = append(g.Ownerships, g.Ownerships[0])
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership invalid percentage", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].Percentage = dec("1.1")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership invalid goodwill method", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].GoodwillMethod = GoodwillMethod("bad")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership full goodwill missing NCI fair value", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].GoodwillMethod = FullGoodwill
		g.Ownerships[0].NCIAtFairValue = dec("0")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership bad investment mapping type", func(t *testing.T) {
		g, tbs := basicFixture()
		// "equity" maps to parent-equity (equity type), so it cannot be used as investment asset.
		g.Ownerships[0].InvestmentAccountID = "equity"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership bad goodwill account type", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships[0].GoodwillAccountID = "parent-equity"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("subsidiary missing ownership", func(t *testing.T) {
		g, tbs := basicFixture()
		g.Ownerships = nil
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("ownership cycle", func(t *testing.T) {
		g, tbs := basicFixture()
		grandchildID := "00000000-0000-4000-8000-000000000003"
		g.Entities = append(g.Entities, Entity{ID: grandchildID, FunctionalCurrency: "USD"})
		g.Mappings = append(g.Mappings,
			AccountMapping{EntityID: grandchildID, SourceAccountID: "cash", GroupAccountID: "cash", RateClass: RateClosing},
			AccountMapping{EntityID: grandchildID, SourceAccountID: "equity", GroupAccountID: "sub-equity", RateClass: RateHistorical, HistoricalDate: dt(2024, 1, 1)},
		)
		g.Ownerships = append(g.Ownerships, Ownership{
			ParentEntityID: subCompanyID, SubsidiaryEntityID: grandchildID, Percentage: dec("1"),
			ControlBasis: "c", ControlEvidenceReference: "e", AcquisitionDate: dt(2024, 1, 1),
			Consideration: dec("1"), FairValueNetAssets: dec("1"), InvestmentAccountID: "investment",
			GoodwillAccountID: "goodwill", NCIAccountID: "parent-equity", ParentRetainedEarningsAccountID: "retained",
		})
		// create cycle: parent->sub exists, sub->grandchild, grandchild->sub
		g.Ownerships[1].ParentEntityID = grandchildID
		g.Ownerships[0].ParentEntityID = grandchildID // break chain to parent too? better make cycle sub->grandchild->sub
		g.Ownerships[0].ParentEntityID = parentCompanyID
		g.Ownerships[1].ParentEntityID = subCompanyID
		// add third ownership creating cycle grandchild -> sub? no, duplicate subsidiary. Instead cycle by making sub owned by grandchild.
		g.Ownerships[0].ParentEntityID = grandchildID
		tbs = append(tbs, TrialBalance{EntityID: grandchildID, StartDate: g.Period.StartDate, EndDate: g.Period.EndDate, Currency: "USD", Lines: []TrialBalanceLine{{AccountID: "cash", EndingDebit: dec("1")}, {AccountID: "equity", EndingCredit: dec("1")}}})
		// need investment mapping for grandchild as parent? ownership[0] now parent grandchild needs investment mapping
		g.Mappings = append(g.Mappings, AccountMapping{EntityID: grandchildID, SourceAccountID: "investment", GroupAccountID: "investment", RateClass: RateClosing})
		tbs[2].Lines = append(tbs[2].Lines, TrialBalanceLine{AccountID: "investment", EndingDebit: dec("0")})
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("translation reserve bad type", func(t *testing.T) {
		g, tbs := basicFixture()
		g.TranslationReserveAccountID = "cash"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("bargain purchase gain bad type", func(t *testing.T) {
		g, tbs := basicFixture()
		g.BargainPurchaseGainAccountID = "cash"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})

	// rule validation
	t.Run("rule duplicate id", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Rules.IntercompanyTrading[0].ID = g.Rules.IntercompanyBalances[0].ID
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("bad intercompany balance mapping", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Rules.IntercompanyBalances[0].ReceivableAccountID = "missing"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("bad trading mapping", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Rules.IntercompanyTrading[0].SalesAccountID = "missing"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("bad inventory rule", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Rules.UnrealizedInventory[0].UnrealizedProfit = dec("0")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("inventory rule bad expense account", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Rules.UnrealizedInventory[0].ExpenseGroupAccountID = "cash"
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("scope mismatch", func(t *testing.T) {
		g, tbs := eliminationFixture()
		g.Policies.EliminationScope = PolicyScopeNone
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrMissingConsolidationPolicy) {
			t.Fatalf("err=%v", err)
		}
	})

	_ = validGroup
	_ = validTBs
}

func TestR2ExchangeRateAndHelpers(t *testing.T) {
	g, tbs := basicFixture()
	g.ReportingCurrency = "USD"
	g.Entities[1].FunctionalCurrency = "EUR"
	tbs[1].Currency = "EUR"
	// missing rate provider
	if _, err := NewEngine(nil).Consolidate(g, tbs); !errors.Is(err, ErrMissingExchangeRate) {
		t.Fatalf("err=%v", err)
	}
	// unsupported rate class
	g2, tbs2 := basicFixture()
	g2.Entities[1].FunctionalCurrency = "EUR"
	tbs2[1].Currency = "EUR"
	g2.Mappings = replaceMapping(g2.Mappings, AccountMapping{EntityID: subCompanyID, SourceAccountID: "cash", GroupAccountID: "cash", RateClass: RateClass("bad")})
	if _, err := NewEngine(&testRates{values: map[RateClass]decimal.Decimal{RateClosing: dec("1")}}).Consolidate(g2, tbs2); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
	// rate provider error
	if _, err := NewEngine(&testRates{values: map[RateClass]decimal.Decimal{}}).Consolidate(g, tbs); !errors.Is(err, ErrMissingExchangeRate) {
		t.Fatalf("err=%v", err)
	}
	// non-positive rate
	if _, err := NewEngine(&testRates{values: map[RateClass]decimal.Decimal{RateClosing: dec("0"), RateHistorical: dec("1")}}).Consolidate(g, tbs); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}

	if validAccountType(AccountType("x")) {
		t.Fatal("expected invalid")
	}
	for _, at := range []AccountType{AccountAsset, AccountLiability, AccountEquity, AccountRevenue, AccountExpense} {
		if !validAccountType(at) {
			t.Fatalf("expected valid %s", at)
		}
	}
	if validCurrency("usd") || validCurrency("US") || validCurrency("ZZZ") {
		t.Fatal("expected invalid currency")
	}
	if !validCurrency("USD") {
		t.Fatal("USD should be valid")
	}
}

func TestR2AutoDiscoverFromAccountNames(t *testing.T) {
	group := Group{
		Entities: []Entity{{ID: "PARENT"}, {ID: "SUB"}},
		Mappings: []AccountMapping{
			{EntityID: "PARENT", SourceAccountID: "IC_REC_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_PAY_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_SALE_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_EXP_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_AR_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_AP_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_REV_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_COST_SUB"},
			{EntityID: "PARENT", SourceAccountID: "IC_PURCH_SUB"},
			{EntityID: "PARENT", SourceAccountID: "PLAIN"},
			{EntityID: "SUB", SourceAccountID: "IC_REC_PARENT"},
		},
	}
	tags := AutoDiscoverFromAccountNames(group)
	kinds := map[IntercompanyKind]int{}
	for _, tag := range tags {
		kinds[tag.Kind]++
		if tag.CounterpartyEntityID != "SUB" && tag.CounterpartyEntityID != "PARENT" {
			t.Fatalf("unexpected counterparty: %+v", tag)
		}
	}
	if kinds[KindBalanceReceivable] < 2 || kinds[KindBalancePayable] < 2 || kinds[KindTradingSales] < 2 || kinds[KindTradingExpense] < 3 {
		t.Fatalf("unexpected kinds: %+v kinds=%+v", tags, kinds)
	}

	// discover elimination rules pairing
	rules := DiscoverEliminationRules(Group{
		Entities: group.Entities,
		Rules:    EliminationRules{UnrealizedInventory: []UnrealizedInventoryRule{{ID: "keep"}}},
	}, []IntercompanyAccountTag{
		{EntityID: "PARENT", SourceAccountID: "AR_SUB", CounterpartyEntityID: "SUB", Kind: KindBalanceReceivable},
		{EntityID: "SUB", SourceAccountID: "AP_PARENT", CounterpartyEntityID: "PARENT", Kind: KindBalancePayable},
		{EntityID: "PARENT", SourceAccountID: "SALE_SUB", CounterpartyEntityID: "SUB", Kind: KindTradingSales},
		{EntityID: "SUB", SourceAccountID: "PURCH_PARENT", CounterpartyEntityID: "PARENT", Kind: KindTradingExpense},
	})
	if len(rules.IntercompanyBalances) != 1 || len(rules.IntercompanyTrading) != 1 || len(rules.UnrealizedInventory) != 1 {
		t.Fatalf("rules=%+v", rules)
	}
}
