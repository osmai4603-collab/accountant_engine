package sdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	kerneljournal "github.com/osmai4603-collab/accountant_engine/internal/kernel/journal"
	kernelposting "github.com/osmai4603-collab/accountant_engine/internal/kernel/posting"
	financialtypes "github.com/osmai4603-collab/accountant_engine/internal/kernel/types"
	postingcompat "github.com/osmai4603-collab/accountant_engine/internal/orbitals/postingcompat"
	"github.com/osmai4603-collab/accountant_engine/internal/orbitals/subledgers"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/pkg/spi/storage"
)

type r3InvoiceRepo struct {
	subledgers.ReceivableRepository
	account masterdata.Account
	reads   int
}

func (r *r3InvoiceRepo) GetAccountByIDForCompany(context.Context, uuid.UUID, uuid.UUID) (masterdata.Account, error) {
	r.reads++
	return r.account, nil
}

type r3AssetRepo struct {
	assets map[uuid.UUID]subledgers.FixedAsset
}

func (r *r3AssetRepo) SaveFixedAsset(_ context.Context, asset subledgers.FixedAsset) error {
	if r.assets == nil {
		r.assets = make(map[uuid.UUID]subledgers.FixedAsset)
	}
	r.assets[asset.ID] = asset
	return nil
}
func (r *r3AssetRepo) GetFixedAsset(_ context.Context, companyID, assetID uuid.UUID) (subledgers.FixedAsset, error) {
	asset, ok := r.assets[assetID]
	if !ok {
		return subledgers.FixedAsset{}, subledgers.ErrNotFound
	}
	if asset.CompanyID != companyID {
		return subledgers.FixedAsset{}, subledgers.ErrCompanyMismatch
	}
	return asset, nil
}
func (r *r3AssetRepo) ListFixedAssets(context.Context) ([]subledgers.FixedAsset, error) {
	assets := make([]subledgers.FixedAsset, 0, len(r.assets))
	for _, asset := range r.assets {
		assets = append(assets, asset)
	}
	return assets, nil
}
func (r *r3AssetRepo) SaveFixedAssetDraft(context.Context, subledgers.FixedAsset, postingcompat.JournalEntry) error {
	return nil
}
func (r *r3AssetRepo) SaveFixedAssetOperationDraft(context.Context, subledgers.FixedAsset, subledgers.FixedAsset, postingcompat.JournalEntry) error {
	return nil
}
func (r *r3AssetRepo) ConfirmFixedAssetMutation(_ context.Context, _ subledgers.FixedAsset, updated subledgers.FixedAsset, _ postingcompat.JournalEntry) error {
	return r.SaveFixedAsset(context.Background(), updated)
}

func TestR3SubledgerOpenLineAndFixedAssetMutationsUseKernelStorage(t *testing.T) {
	ctx := context.Background()
	adapter, ports, fixture, companyID := observerTestFixture(t)
	defer adapter.Close()
	service, err := sdk.NewApplicationService(ports)
	if err != nil {
		t.Fatal(err)
	}
	poster, ok := service.(subledgers.SubledgerPostingService)
	if !ok {
		t.Fatal("SDK application service is missing subledger posting capabilities")
	}

	controlID := types.NewAccountID()
	must(t, adapter.MasterDataStore().CreateAccount(ctx, masterdata.Account{
		ID: controlID, CompanyID: companyID, Code: "1100", Name: "Receivables", Type: masterdata.AccountTypeAsset,
		NormalBalance: masterdata.NormalBalanceDebit, Currency: "USD", IsActive: true,
		IsControlAccount: true, IsReconcilable: true,
	}))
	partnerID := uuid.New()
	amount := mustMoney(t, "100", "USD")
	repo := &r3InvoiceRepo{account: masterdata.Account{
		ID: controlID, CompanyID: companyID, Code: "1100", Name: "Receivables", Type: masterdata.AccountTypeAsset,
		IsControlAccount: true, IsReconcilable: true,
	}}
	validControlAccount := repo.account
	ledger := subledgers.NewReceivableLedgerForCompany(repo, uuid.UUID(companyID))
	draft := invoiceDraftFromFixture(fixture, uuid.New(), controlID)
	fault := errors.New("lost response after atomic invoice posting")
	unknownCtx := storage.WithFaultInjector(storage.WithCompanyContext(ctx, companyID), func(point storage.FaultPoint) error {
		if point == storage.FaultAfterCommit {
			return fault
		}
		return nil
	})
	if _, err := ledger.PostInvoiceEntryContext(unknownCtx, poster, &draft, partnerID, uuid.UUID(controlID), amount,
		fixture.EffectiveDate, fixture.EffectiveDate.AddDate(0, 1, 0), "INV-R3", "poster"); !errors.Is(err, fault) {
		t.Fatalf("invoice unknown outcome = %v", err)
	}
	if repo.reads != 1 {
		t.Fatalf("control account reads after first attempt = %d", repo.reads)
	}
	line, err := ledger.PostInvoiceEntryContext(storage.WithCompanyContext(ctx, companyID), poster, &draft, partnerID,
		uuid.UUID(controlID), amount, fixture.EffectiveDate, fixture.EffectiveDate.AddDate(0, 1, 0), "INV-R3", "poster")
	if err != nil || line.JournalEntryID != draft.ID || repo.reads != 1 {
		t.Fatalf("invoice retry = %+v, reads=%d, err=%v", line, repo.reads, err)
	}
	lineJSON, err := adapter.Driver().GetOpenLineJSON(storage.WithCompanyContext(ctx, companyID), financialtypes.CompanyID(companyID), line.ID)
	if err != nil {
		t.Fatal(err)
	}
	var storedLine subledgers.OpenLine
	if err := json.Unmarshal(lineJSON, &storedLine); err != nil || storedLine.ID != line.ID || storedLine.CompanyID != uuid.UUID(companyID) {
		t.Fatalf("stored open line = %+v, %v", storedLine, err)
	}
	posted, err := ports.Entries.GetEntry(ctx, companyID, types.JournalEntryID(draft.ID))
	if err != nil || posted.Status != journal.EntryPosted {
		t.Fatalf("posted invoice entry = %+v, %v", posted, err)
	}

	wrongControlID := types.NewAccountID()
	wrongControlAccount := masterdata.Account{ID: wrongControlID, CompanyID: companyID, Code: "1199", Name: "Not a control account",
		Type: masterdata.AccountTypeAsset, NormalBalance: masterdata.NormalBalanceDebit, Currency: "USD", IsActive: true}
	must(t, adapter.MasterDataStore().CreateAccount(ctx, wrongControlAccount))
	repo.account = wrongControlAccount
	wrongControlDraft := invoiceDraftFromFixture(fixture, uuid.New(), wrongControlID)
	if _, err := ledger.PostInvoiceEntryContext(storage.WithCompanyContext(ctx, companyID), poster, &wrongControlDraft,
		partnerID, uuid.UUID(wrongControlID), amount, fixture.EffectiveDate, fixture.EffectiveDate, "INV-BAD-CONTROL", "poster"); !errors.Is(err, subledgers.ErrInvalidControlAccount) {
		t.Fatalf("invalid control account = %v", err)
	}
	repo.account = validControlAccount
	closedPeriodDraft := invoiceDraftFromFixture(fixture, uuid.New(), controlID)
	closedPeriodDraft.EntryDate = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	closedPeriodDraft.Date = closedPeriodDraft.EntryDate
	if _, err := ledger.PostInvoiceEntryContext(storage.WithCompanyContext(ctx, companyID), poster, &closedPeriodDraft,
		partnerID, uuid.UUID(controlID), amount, closedPeriodDraft.EntryDate, closedPeriodDraft.EntryDate.AddDate(0, 1, 0), "INV-CLOSED-PERIOD", "poster"); err == nil {
		t.Fatal("expected closed period rejection")
	}
	closedLineID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(companyID.String()+":"+closedPeriodDraft.ID.String()+":"+string(subledgers.LineReceivable)))
	if _, err := adapter.Driver().GetOpenLineJSON(ctx, financialtypes.CompanyID(companyID), closedLineID); err == nil {
		t.Fatal("open line was saved for a rejected closed-period posting")
	}

	assetID := uuid.New()
	assetExpected := json.RawMessage(r3AssetJSON(t, assetID, uuid.UUID(companyID), "1000"))
	assetUpdated := json.RawMessage(r3AssetJSON(t, assetID, uuid.UUID(companyID), "900"))
	if err := adapter.Driver().PutFixedAssetJSON(storage.WithCompanyContext(ctx, companyID), financialtypes.CompanyID(companyID), assetID, assetExpected); err != nil {
		t.Fatal(err)
	}
	assetEntry := kernelDraftFromFixture(fixture, types.NewJournalEntryID())
	assetOpts := kernelposting.PostOptions{ActorID: "poster", IdempotencyKey: "r3-fixed-asset", Reason: "fixed asset depreciation",
		CallerPayload: json.RawMessage(`{"operation":"depreciate","asset":"r3"}`), Mutation: &kernelposting.AtomicPostingMutation{
			Kind: kernelposting.AtomicMutationFixedAssetUpdate, CompanyID: financialtypes.CompanyID(companyID), RecordID: assetID,
			ExpectedData: assetExpected, UpdatedData: assetUpdated,
		}}
	postedAsset, err := poster.PostSubledgerEntry(storage.WithCompanyContext(ctx, companyID), assetEntry, assetOpts)
	if err != nil || postedAsset.Status != kerneljournal.EntryPosted {
		t.Fatalf("fixed asset posting = %+v, %v", postedAsset, err)
	}
	assetJSON, err := adapter.Driver().GetFixedAssetJSON(ctx, financialtypes.CompanyID(companyID), assetID)
	if err != nil || string(assetJSON) != string(assetUpdated) {
		t.Fatalf("fixed asset JSON = %s, %v", assetJSON, err)
	}

	staleEntry := kernelDraftFromFixture(fixture, types.NewJournalEntryID())
	staleOpts := assetOpts
	staleOpts.IdempotencyKey = "r3-fixed-asset-stale"
	staleOpts.CallerPayload = json.RawMessage(`{"operation":"depreciate","asset":"r3-stale"}`)
	staleOpts.Mutation = &kernelposting.AtomicPostingMutation{Kind: kernelposting.AtomicMutationFixedAssetUpdate,
		CompanyID: financialtypes.CompanyID(companyID), RecordID: assetID, ExpectedData: assetExpected, UpdatedData: assetUpdated}
	if _, err := poster.PostSubledgerEntry(storage.WithCompanyContext(ctx, companyID), staleEntry, staleOpts); !errors.Is(err, storage.ErrConcurrentModification) {
		t.Fatalf("stale fixed asset CAS = %v", err)
	}
}

func TestR3FixedAssetOperationsUseKernelPipelineAndTypedCAS(t *testing.T) {
	ctx := context.Background()
	adapter, ports, fixture, companyID := observerTestFixture(t)
	defer adapter.Close()
	application, err := sdk.NewApplicationService(ports)
	if err != nil {
		t.Fatal(err)
	}
	poster := application.(subledgers.SubledgerPostingService)
	company := uuid.UUID(companyID)
	assetAccount, expenseAccount := uuid.UUID(fixture.Lines[0].AccountID), uuid.UUID(fixture.Lines[1].AccountID)
	createAsset := func(isCWIP bool) (subledgers.FixedAsset, *r3AssetRepo, *subledgers.FixedAssetLedger) {
		asset := subledgers.FixedAsset{CompanyID: company, ID: uuid.New(), HistoricalCost: mustMoney(t, "1000", "USD"),
			SalvageValue: mustMoney(t, "0", "USD"), UsefulLifeMonths: 24, RemainingUsefulLifeMonths: 24,
			Method: subledgers.StraightLine, InServiceDate: fixture.EffectiveDate,
			AccumulatedDepreciation: mustMoney(t, "0", "USD"), AccumulatedImpairment: mustMoney(t, "0", "USD"),
			CurrentBookValue: mustMoney(t, "1000", "USD"), ExpenseAccountID: expenseAccount,
			AccumulatedAccountID: assetAccount, AccumulatedImpairmentAccountID: assetAccount,
			AssetAccountID: assetAccount, DisposalCashAccountID: assetAccount,
			DisposalGainAccountID: expenseAccount, DisposalLossAccountID: expenseAccount,
			ImpairmentAccountID: expenseAccount, RevaluationAdjustment: mustMoney(t, "0", "USD"),
			RevaluationSurplus: mustMoney(t, "0", "USD"), RevaluationSurplusAccountID: expenseAccount,
			RevaluationLossAccountID: expenseAccount, IsCWIP: isCWIP}
		if isCWIP {
			asset.CWIPAccountID = expenseAccount
		}
		repo := &r3AssetRepo{assets: make(map[uuid.UUID]subledgers.FixedAsset)}
		if err := repo.SaveFixedAsset(ctx, asset); err != nil {
			t.Fatal(err)
		}
		assetJSON, err := json.Marshal(asset)
		if err != nil {
			t.Fatal(err)
		}
		if err := adapter.Driver().PutFixedAssetJSON(storage.WithCompanyContext(ctx, companyID), financialtypes.CompanyID(companyID), asset.ID, assetJSON); err != nil {
			t.Fatal(err)
		}
		return asset, repo, subledgers.NewFixedAssetLedgerForCompany(repo, nil, company)
	}
	readAsset := func(id uuid.UUID) subledgers.FixedAsset {
		t.Helper()
		data, err := adapter.Driver().GetFixedAssetJSON(ctx, financialtypes.CompanyID(companyID), id)
		if err != nil {
			t.Fatal(err)
		}
		var asset subledgers.FixedAsset
		if err := json.Unmarshal(data, &asset); err != nil {
			t.Fatal(err)
		}
		return asset
	}
	journalID := uuid.UUID(fixture.JournalID)
	validDate := fixture.EffectiveDate.AddDate(0, 1, 0)

	t.Run("depreciation", func(t *testing.T) {
		asset, _, ledger := createAsset(false)
		entry, err := ledger.DepreciateAssetAtomic(ctx, poster, asset.ID, journalID, validDate, "poster", "r3-depreciation")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || !updated.LastDepreciationDate.Equal(validDate) || len(updated.AppliedEntryIDs) != 1 {
			t.Fatalf("depreciation entry=%+v asset=%+v err=%v", entry, updated, err)
		}
		replay, err := ledger.DepreciateAssetAtomic(ctx, poster, asset.ID, journalID, validDate, "poster", "r3-depreciation")
		if err != nil || replay.ID != entry.ID || replay.SequenceNumber != entry.SequenceNumber {
			t.Fatalf("depreciation replay=%+v err=%v", replay, err)
		}
	})

	t.Run("revaluation", func(t *testing.T) {
		asset, _, ledger := createAsset(false)
		entry, err := ledger.RevalueAssetAtomic(ctx, poster, asset.ID, journalID, mustMoney(t, "1200", "USD"), validDate, "poster", "r3-revaluation")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || !updated.CurrentBookValue.Equal(mustMoney(t, "1200", "USD")) || !updated.LastRevaluationDate.Equal(validDate) {
			t.Fatalf("revaluation entry=%+v asset=%+v err=%v", entry, updated, err)
		}
	})

	t.Run("disposal", func(t *testing.T) {
		asset, repo, ledger := createAsset(false)
		asset.AccumulatedDepreciation = mustMoney(t, "100", "USD")
		asset.CurrentBookValue = mustMoney(t, "900", "USD")
		if err := repo.SaveFixedAsset(ctx, asset); err != nil {
			t.Fatal(err)
		}
		assetJSON, err := json.Marshal(asset)
		if err != nil {
			t.Fatal(err)
		}
		if err := adapter.Driver().PutFixedAssetJSON(ctx, financialtypes.CompanyID(companyID), asset.ID, assetJSON); err != nil {
			t.Fatal(err)
		}
		entry, err := ledger.DisposeAssetAtomic(ctx, poster, asset.ID, validDate, mustMoney(t, "900", "USD"), journalID, "poster", "r3-disposal")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || updated.DisposedAt == nil || len(updated.AppliedEntryIDs) != 1 {
			t.Fatalf("disposal entry=%+v asset=%+v err=%v", entry, updated, err)
		}
	})

	t.Run("impairment", func(t *testing.T) {
		asset, _, ledger := createAsset(false)
		entry, err := ledger.ImpairAssetAtomic(ctx, poster, asset.ID, mustMoney(t, "200", "USD"), journalID, validDate, "poster", "r3-impairment")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || !updated.CurrentBookValue.Equal(mustMoney(t, "800", "USD")) || !updated.AccumulatedImpairment.Equal(mustMoney(t, "200", "USD")) {
			t.Fatalf("impairment entry=%+v asset=%+v err=%v", entry, updated, err)
		}
	})

	t.Run("post impairment", func(t *testing.T) {
		asset, _, ledger := createAsset(false)
		entry, err := ledger.PostImpairmentAtomic(ctx, poster, asset.ID, mustMoney(t, "800", "USD"), journalID, validDate, "poster", "r3-post-impairment")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || !updated.CurrentBookValue.Equal(mustMoney(t, "800", "USD")) || !updated.AccumulatedImpairment.Equal(mustMoney(t, "200", "USD")) {
			t.Fatalf("post impairment entry=%+v asset=%+v err=%v", entry, updated, err)
		}
	})

	t.Run("CWIP capitalization", func(t *testing.T) {
		asset, _, ledger := createAsset(true)
		entry, err := ledger.CapitalizeCWIPAtomic(ctx, poster, asset.ID, journalID, validDate, "poster", "r3-cwip")
		updated := readAsset(asset.ID)
		if err != nil || entry.Status != postingcompat.EntryPosted || updated.IsCWIP || updated.CWIPAccountID != uuid.Nil || len(updated.AppliedEntryIDs) != 1 {
			t.Fatalf("CWIP entry=%+v asset=%+v err=%v", entry, updated, err)
		}
	})

	t.Run("unqualified account and closed period reject before storage", func(t *testing.T) {
		asset, repo, ledger := createAsset(false)
		asset.ExpenseAccountID = uuid.New()
		if err := repo.SaveFixedAsset(ctx, asset); err != nil {
			t.Fatal(err)
		}
		assetJSON, _ := json.Marshal(asset)
		if err := adapter.Driver().PutFixedAssetJSON(ctx, financialtypes.CompanyID(companyID), asset.ID, assetJSON); err != nil {
			t.Fatal(err)
		}
		if _, err := ledger.DepreciateAssetAtomic(ctx, poster, asset.ID, journalID, validDate, "poster", "r3-bad-account"); err == nil {
			t.Fatal("expected unqualified expense account rejection")
		}
		if got := readAsset(asset.ID); !got.CurrentBookValue.Equal(asset.CurrentBookValue) || got.LastDepreciationDate.IsZero() == false {
			t.Fatalf("asset changed after invalid account: %+v", got)
		}
		periodAsset, _, periodLedger := createAsset(false)
		before := readAsset(periodAsset.ID)
		if _, err := periodLedger.RevalueAssetAtomic(ctx, poster, periodAsset.ID, journalID, mustMoney(t, "1100", "USD"), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "poster", "r3-closed-period"); err == nil {
			t.Fatal("expected closed period rejection")
		}
		after := readAsset(periodAsset.ID)
		if !after.CurrentBookValue.Equal(before.CurrentBookValue) {
			t.Fatalf("asset changed after closed-period rejection: %+v", after)
		}
	})
}

func invoiceDraftFromFixture(fixture journal.JournalEntry, id uuid.UUID, controlID types.AccountID) postingcompat.JournalEntry {
	zero, _ := types.NewMoneyFromString("0", "USD")
	amount := fixture.Lines[0].TransactionAmount
	return postingcompat.JournalEntry{
		ID: id, CompanyID: uuid.UUID(fixture.CompanyID), JournalID: uuid.UUID(fixture.JournalID), PeriodID: uuid.UUID(fixture.FiscalPeriodID),
		EntryDate: fixture.EffectiveDate, Date: fixture.EffectiveDate, Status: postingcompat.EntryDraft,
		TransactionCurrency: "USD", ExchangeRate: fixture.ExchangeRate, CreatedBy: "poster", CreatedAt: time.Now().UTC(),
		Lines: []postingcompat.JournalEntryLine{
			{CompanyID: uuid.UUID(fixture.CompanyID), ID: uuid.New(), AccountID: uuid.UUID(controlID), Debit: amount, Credit: zero,
				FunctionalDebit: amount, FunctionalCredit: zero},
			{CompanyID: uuid.UUID(fixture.CompanyID), ID: uuid.New(), AccountID: uuid.UUID(fixture.Lines[1].AccountID), Debit: zero, Credit: amount,
				FunctionalDebit: zero, FunctionalCredit: amount},
		},
	}
}

func kernelDraftFromFixture(fixture journal.JournalEntry, id types.JournalEntryID) kerneljournal.JournalEntry {
	lines := make([]kerneljournal.EntryLine, len(fixture.Lines))
	for i, line := range fixture.Lines {
		lines[i] = kerneljournal.EntryLine{ID: financialtypes.JournalEntryLineID(line.ID), AccountID: financialtypes.AccountID(line.AccountID),
			TransactionAmount: line.TransactionAmount, TransactionCurrency: line.TransactionCurrency, ExchangeRate: line.ExchangeRate,
			FunctionalDebit: line.FunctionalDebit, FunctionalCredit: line.FunctionalCredit}
	}
	return kerneljournal.JournalEntry{ID: financialtypes.JournalEntryID(id), CompanyID: financialtypes.CompanyID(fixture.CompanyID),
		JournalID: financialtypes.JournalID(fixture.JournalID), FiscalPeriodID: financialtypes.FiscalPeriodID(fixture.FiscalPeriodID),
		Status: kerneljournal.EntryDraft, Classification: kerneljournal.EntryClassRegular, EffectiveDate: fixture.EffectiveDate,
		TransactionCurrency: fixture.TransactionCurrency, ExchangeRate: fixture.ExchangeRate, CreatedBy: "poster", CreatedAt: time.Now().UTC(), Lines: lines}
}

func r3AssetJSON(t *testing.T, id, companyID uuid.UUID, bookValue string) []byte {
	t.Helper()
	data, err := json.Marshal(struct {
		ID        uuid.UUID
		CompanyID uuid.UUID
		BookValue string
	}{id, companyID, bookValue})
	if err != nil {
		t.Fatal(err)
	}
	return data
}
