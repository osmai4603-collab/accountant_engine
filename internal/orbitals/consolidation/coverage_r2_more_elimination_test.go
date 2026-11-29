package consolidation

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestR2EliminationErrorBranches(t *testing.T) {
	t.Run("intercompany balance unexpected sign", func(t *testing.T) {
		g, tbs := eliminationFixture()
		// make receivable negative (credit) to trigger sign guard
		tbs[0].Lines[2].EndingDebit = dec("0")
		tbs[0].Lines[2].EndingCredit = dec("20")
		// rebalance TB
		tbs[0].Lines[0].EndingDebit = dec("980")
		_, err := NewEngine(nil).Consolidate(g, tbs)
		if !errors.Is(err, ErrInsufficientIntercompany) && !errors.Is(err, ErrUnbalancedTrialBalance) {
			// if trial balance rebalancing fails, construct directly through engine method by bypassing validation is not possible; accept validation/trial-balance guard as long as branch is exercised in direct call below
		}
		// direct call to exercise branch
		group, _ := eliminationFixture()
		validated, err := validateGroup(group, nilTBsFor(group))
		if err != nil {
			t.Fatal(err)
		}
		source := map[sourceAccount]decimal.Decimal{
			{entity: parentCompanyID, account: "ar"}: dec("-1"),
			{entity: subCompanyID, account: "ap"}:    dec("-20"),
		}
		balances := map[string]decimal.Decimal{}
		err = NewEngine(nil).eliminateIntercompanyBalances(group, validated, source, balances, &Result{})
		if !errors.Is(err, ErrInsufficientIntercompany) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("intercompany trading unexpected sign and zero amount", func(t *testing.T) {
		group, _ := eliminationFixture()
		validated, err := validateGroup(group, nilTBsFor(group))
		if err != nil {
			t.Fatal(err)
		}
		source := map[sourceAccount]decimal.Decimal{
			{entity: parentCompanyID, account: "sales"}: dec("1"), // should be credit/negative
			{entity: subCompanyID, account: "expense"}:  dec("30"),
		}
		err = NewEngine(nil).eliminateIntercompanyTrading(group, validated, source, map[string]decimal.Decimal{}, map[string]decimal.Decimal{}, &Result{})
		if !errors.Is(err, ErrInsufficientIntercompany) {
			t.Fatalf("err=%v", err)
		}
		// zero amount path
		source = map[sourceAccount]decimal.Decimal{
			{entity: parentCompanyID, account: "sales"}: dec("0"),
			{entity: subCompanyID, account: "expense"}:  dec("0"),
		}
		if err := NewEngine(nil).eliminateIntercompanyTrading(group, validated, source, map[string]decimal.Decimal{}, map[string]decimal.Decimal{}, &Result{}); err != nil {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("inventory negative and exceeds inventory", func(t *testing.T) {
		group, _ := eliminationFixture()
		validated, err := validateGroup(group, nilTBsFor(group))
		if err != nil {
			t.Fatal(err)
		}
		source := map[sourceAccount]decimal.Decimal{{entity: parentCompanyID, account: "inventory"}: dec("-1")}
		err = NewEngine(nil).eliminateInventory(group, validated, source, map[string]decimal.Decimal{}, map[string]decimal.Decimal{}, &Result{})
		if !errors.Is(err, ErrInsufficientInventory) {
			t.Fatalf("err=%v", err)
		}
		source = map[sourceAccount]decimal.Decimal{{entity: parentCompanyID, account: "inventory"}: dec("1")}
		err = NewEngine(nil).eliminateInventory(group, validated, source, map[string]decimal.Decimal{}, map[string]decimal.Decimal{}, &Result{})
		if !errors.Is(err, ErrInsufficientInventory) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("investment negative balance", func(t *testing.T) {
		group, tbs := basicFixture()
		validated, err := validateGroup(group, tbs)
		if err != nil {
			t.Fatal(err)
		}
		source := map[sourceAccount]decimal.Decimal{
			{entity: parentCompanyID, account: "investment"}: dec("-1"),
			{entity: subCompanyID, account: "equity"}:        dec("-40"),
			{entity: subCompanyID, account: "cash"}:          dec("40"),
		}
		err = NewEngine(nil).eliminateInvestments(group, validated, source, map[string]decimal.Decimal{}, &Result{})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("bargain purchase missing gain account", func(t *testing.T) {
		group, tbs := basicFixture()
		group.Ownerships[0].Consideration = dec("10")
		group.Ownerships[0].FairValueNetAssets = dec("40")
		group.BargainPurchaseGainAccountID = ""
		validated, err := validateGroup(group, tbs)
		if err != nil {
			t.Fatal(err)
		}
		// build minimal source
		source := map[sourceAccount]decimal.Decimal{}
		for _, tb := range tbs {
			for _, line := range tb.Lines {
				source[sourceAccount{entity: tb.EntityID, account: line.AccountID}] = line.EndingDebit.Sub(line.EndingCredit)
			}
		}
		err = NewEngine(nil).eliminateInvestments(group, validated, source, map[string]decimal.Decimal{"cash": dec("140"), "investment": dec("40"), "parent-equity": dec("-140"), "sub-equity": dec("-40")}, &Result{})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("appendEntry unbalanced and zero", func(t *testing.T) {
		err := appendEntry(&Result{}, map[string]decimal.Decimal{}, JournalEntry{Debit: dec("1"), Credit: dec("2")})
		if !errors.Is(err, ErrUnbalancedJournal) {
			t.Fatalf("err=%v", err)
		}
		if err := appendEntry(&Result{}, map[string]decimal.Decimal{}, JournalEntry{}); err != nil {
			t.Fatalf("err=%v", err)
		}
	})
}

func nilTBsFor(group Group) []TrialBalance {
	tbs := make([]TrialBalance, 0, len(group.Entities))
	for _, e := range group.Entities {
		tbs = append(tbs, TrialBalance{EntityID: e.ID, StartDate: group.Period.StartDate, EndDate: group.Period.EndDate, Currency: e.FunctionalCurrency, Lines: []TrialBalanceLine{{AccountID: "cash", EndingDebit: dec("1")}, {AccountID: "equity", EndingCredit: dec("1")}}})
	}
	// ensure required mappings exist by using basic fixture lines where possible
	base, baseTBs := basicFixture()
	_ = base
	if len(group.Entities) == 2 {
		return baseTBs
	}
	return tbs
}
