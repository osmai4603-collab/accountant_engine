package contract_parity

import (
	"context"
	"testing"
	"time"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicapplication "github.com/osmai4603-collab/accountant_engine/pkg/spi/application"
	"github.com/shopspring/decimal"
)

// p4AccountingOutcome is the adapter-observable accounting result of the same
// business scenario. Generated IDs are deliberately excluded: only domain
// facts that the public contract says should agree are compared.
type p4AccountingOutcome struct {
	PostedStatus         journal.EntryStatus
	ReversalStatus       journal.EntryStatus
	OriginalStatus       journal.EntryStatus
	BalanceAfterPost     string
	BalanceAfterReversal string
}

// TestP4AccountingDomainParity compares create -> validate -> post -> reverse
// and the resulting balances/trial balance on Memory and PostgreSQL. It does
// not compare durability, foreign-key enforcement, deadlock detection or
// restart recovery: those are declared adapter capabilities, not accounting
// domain parity properties.
func TestP4AccountingDomainParity(t *testing.T) {
	outcomes := make(map[string]p4AccountingOutcome)

	ForEachStorageAdapter(t, "P4AccountingDomainParity", func(t *testing.T, h *StorageAdapterHarness, f UnifiedFixture) {
		ctx := context.Background()
		h.DeclareSemanticDifference("accounting parity excludes adapter-specific durability, FK enforcement, savepoints and deadlock detection; PostgreSQL alone guarantees durable restart recovery")

		engine, err := sdk.NewBuilder(sdk.WithStoragePorts(h.Ports)).Build(ctx)
		if err != nil {
			t.Fatalf("%s: build engine: %v", h.Name, err)
		}
		defer func() { _ = engine.Close() }()
		appSvc, err := sdk.NewApplicationService(h.Ports)
		if err != nil {
			t.Fatalf("%s: build application service: %v", h.Name, err)
		}

		amount, err := types.NewMoneyFromString("150.00", f.FunctionalCurrency)
		if err != nil {
			t.Fatalf("%s: amount: %v", h.Name, err)
		}
		zero, err := types.NewMoneyFromString("0", f.FunctionalCurrency)
		if err != nil {
			t.Fatalf("%s: zero: %v", h.Name, err)
		}
		appCtx := publicapplication.Context{
			Principal: publicapplication.Principal{
				ActorID: "p4-parity-actor", CompanyIDs: []types.CompanyID{f.Company.ID},
			},
			CorrelationID: "p4-parity-" + h.Name,
			SourceSystem:  "contract-parity",
		}
		draft, err := appSvc.CreateDraft(ctx, publicapplication.CreateDraftCommand{
			Context: appCtx, CompanyID: f.Company.ID, JournalID: f.Journal.ID,
			FiscalPeriodID: f.OpenPeriod.ID, EffectiveDate: f.OpenPeriod.StartDate,
			PostingDate: f.OpenPeriod.StartDate, Description: "P4 accounting parity sale",
			TransactionCurrency: f.FunctionalCurrency, ExchangeRate: "1",
			Classification: journal.EntryClassRegular,
			Lines: []journal.EntryLine{
				{ID: types.NewJournalEntryLineID(), AccountID: f.CashAccount.ID, TransactionAmount: amount, TransactionCurrency: f.FunctionalCurrency, ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: amount, FunctionalCredit: zero},
				{ID: types.NewJournalEntryLineID(), AccountID: f.RevenueAccount.ID, TransactionAmount: amount, TransactionCurrency: f.FunctionalCurrency, ExchangeRate: decimal.NewFromInt(1), FunctionalDebit: zero, FunctionalCredit: amount},
			},
		})
		if err != nil {
			t.Fatalf("%s: create draft: %v", h.Name, err)
		}
		postCtx := appCtx
		postCtx.IdempotencyKey = "p4-parity-post-" + h.Name
		postedResult, err := appSvc.Post(ctx, publicapplication.PostEntryCommand{
			Context: postCtx, CompanyID: f.Company.ID, EntryID: draft.Entry.ID,
		})
		if err != nil {
			t.Fatalf("%s: post: %v", h.Name, err)
		}
		posted := postedResult.Entry
		outcome := p4AccountingOutcome{PostedStatus: posted.Status}
		balanceAsOf := f.OpenPeriod.EndDate
		if balanceAsOf.Before(time.Now().UTC()) {
			balanceAsOf = time.Now().UTC().Add(time.Second)
		}

		balanceAfterPost, err := h.Ports.Balance.GetAccountBalance(ctx, f.Company.ID, f.CashAccount.ID, balanceAsOf, f.FunctionalCurrency)
		if err != nil {
			t.Fatalf("%s: balance after post: %v", h.Name, err)
		}
		outcome.BalanceAfterPost = balanceAfterPost.String()
		storedPosted, err := h.Ports.Entries.GetEntry(ctx, f.Company.ID, posted.ID)
		if err != nil {
			t.Fatalf("%s: read post result: %v", h.Name, err)
		}
		t.Logf("%s P4 posted ID=%s status=%s date=%s balanceAsOf=%s currency=%s balance=%s", h.Name, posted.ID, storedPosted.Status, storedPosted.PostingDate, balanceAsOf, f.FunctionalCurrency, balanceAfterPost)

		reverseCtx := appCtx
		reverseCtx.IdempotencyKey = "p4-parity-reverse-" + h.Name
		reversedResult, err := appSvc.Reverse(ctx, publicapplication.ReverseEntryCommand{
			Context: reverseCtx, CompanyID: f.Company.ID, EntryID: posted.ID,
			Reason: "P4 parity reversal", EffectiveDate: f.OpenPeriod.StartDate,
			PostingDate: f.OpenPeriod.StartDate, IdempotencyKey: reverseCtx.IdempotencyKey,
		})
		if err != nil {
			t.Fatalf("%s: reverse: %v", h.Name, err)
		}
		outcome.ReversalStatus = reversedResult.Entry.Status
		original, err := h.Ports.Entries.GetEntry(ctx, f.Company.ID, posted.ID)
		if err != nil {
			t.Fatalf("%s: read original after reversal: %v", h.Name, err)
		}
		outcome.OriginalStatus = original.Status

		balanceAfterReversal, err := h.Ports.Balance.GetAccountBalance(ctx, f.Company.ID, f.CashAccount.ID, balanceAsOf, f.FunctionalCurrency)
		if err != nil {
			t.Fatalf("%s: balance after reversal: %v", h.Name, err)
		}
		outcome.BalanceAfterReversal = balanceAfterReversal.String()

		if outcome.PostedStatus != journal.EntryPosted ||
			outcome.ReversalStatus != journal.EntryPosted ||
			outcome.OriginalStatus != journal.EntryReversed ||
			outcome.BalanceAfterPost != "150" ||
			outcome.BalanceAfterReversal != "0" {
			t.Fatalf("%s: accounting invariant failed: %+v", h.Name, outcome)
		}
		t.Logf("%s accounting outcome: %+v durability=%t", h.Name, outcome, h.Capabilities.GuaranteesDurability)
		outcomes[h.Name] = outcome
	})

	memoryOutcome, memoryOK := outcomes["memory"]
	postgresOutcome, postgresOK := outcomes["postgres"]
	if !memoryOK || !postgresOK {
		t.Skipf("accounting parity not verified on both adapters (memory=%t postgres=%t); see subtest results", memoryOK, postgresOK)
	}
	if memoryOutcome != postgresOutcome {
		t.Fatalf("accounting-domain outcomes differ: memory=%+v postgres=%+v", memoryOutcome, postgresOutcome)
	}
	t.Logf("P4 accounting-domain parity verified on the compared facts; durability remains excluded: %+v", memoryOutcome)
}
