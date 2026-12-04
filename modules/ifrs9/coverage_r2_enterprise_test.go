package ifrs9

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/shopspring/decimal"
)

func r2DerecognitionInput() DerecognitionInput {
	return DerecognitionInput{
		EventID:                 uuid.New(),
		InstrumentID:            uuid.New(),
		Kind:                    DerecognitionTransfer,
		GrossCarryingAmount:     decimal.NewFromInt(1000),
		LossAllowance:           decimal.NewFromInt(50),
		ConsiderationReceived:   decimal.NewFromInt(900),
		Currency:                "USD",
		EffectiveDate:           time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
		TransferConclusion:      TransferFullDerecognition,
		AssessmentSource:        "servicing event",
		HostConclusionRationale: "The contractual transfer criteria have been assessed by the host.",
		HostEvidenceReference:   "R2-TRANSFER-01",
	}
}

func TestR2EvaluateDerecognitionOutcomes(t *testing.T) {
	base := r2DerecognitionInput()
	transfer, err := EvaluateDerecognition(base)
	if err != nil {
		t.Fatal(err)
	}
	if !transfer.Derecognized || !transfer.NetCarryingAmount.Equal(decimal.NewFromInt(950)) ||
		!transfer.DerecognitionGainLoss.Equal(decimal.NewFromInt(-50)) ||
		!transfer.AllowanceReleased.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("transfer result = %+v", transfer)
	}

	substantial := base
	substantial.Kind = DerecognitionModification
	substantial.SubstantialMod = true
	substantial.SubstantialModAssessed = true
	substantial.ModifiedPresentValue = decimal.NewFromInt(1100)
	substantialMod, err := EvaluateDerecognition(substantial)
	if err != nil {
		t.Fatal(err)
	}
	if !substantialMod.Derecognized || !substantialMod.DerecognitionGainLoss.Equal(decimal.NewFromInt(150)) ||
		!substantialMod.AllowanceReleased.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("substantial modification = %+v", substantialMod)
	}

	nonSubstantial := substantial
	nonSubstantial.SubstantialMod = false
	nonSubstantial.ModifiedPresentValue = decimal.NewFromInt(970)
	nonSubstantialMod, err := EvaluateDerecognition(nonSubstantial)
	if err != nil {
		t.Fatal(err)
	}
	if nonSubstantialMod.Derecognized || !nonSubstantialMod.DerecognitionGainLoss.Equal(decimal.NewFromInt(-30)) {
		t.Fatalf("non-substantial modification = %+v", nonSubstantialMod)
	}

	writeOff := base
	writeOff.Kind = DerecognitionWriteOff
	writeOffResult, err := EvaluateDerecognition(writeOff)
	if err != nil {
		t.Fatal(err)
	}
	if !writeOffResult.Derecognized || !writeOffResult.DerecognitionGainLoss.Equal(decimal.NewFromInt(-950)) ||
		!writeOffResult.AllowanceApplied.Equal(decimal.NewFromInt(50)) || !writeOffResult.AllowanceReleased.IsZero() {
		t.Fatalf("write-off result = %+v", writeOffResult)
	}

	overReserved := writeOff
	overReserved.GrossCarryingAmount = decimal.NewFromInt(100)
	overReserved.LossAllowance = decimal.NewFromInt(250)
	if _, err := EvaluateDerecognition(overReserved); err == nil || !strings.Contains(err.Error(), "allowance cannot exceed") {
		t.Fatalf("over-reserved write-off error = %v", err)
	}
}

func TestDerecognitionPartialTransferAndBalancedJournal(t *testing.T) {
	in := r2DerecognitionInput()
	in.LossAllowance = decimal.NewFromInt(100)
	in.ConsiderationReceived = decimal.NewFromInt(230)
	in.TransferConclusion = TransferPartialDerecognition
	in.DerecognizedFairValue = decimal.NewFromInt(25)
	in.RetainedFairValue = decimal.NewFromInt(75)
	result, err := EvaluateDerecognition(in)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Derecognized || !result.DerecognizedGross.Equal(decimal.NewFromInt(250)) ||
		!result.AllowanceReleased.Equal(decimal.NewFromInt(25)) ||
		!result.RetainedGross.Equal(decimal.NewFromInt(750)) ||
		!result.RetainedLossAllowance.Equal(decimal.NewFromInt(75)) ||
		!result.DerecognitionGainLoss.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("partial transfer result = %+v", result)
	}
	accounts := DerecognitionAccounts{
		FinancialAssetAccountID: uuid.New(), LossAllowanceAccountID: uuid.New(),
		ConsiderationAccountID: uuid.New(), FinancialLiabilityAccountID: uuid.New(),
		GainAccountID: uuid.New(), LossAccountID: uuid.New(),
	}
	entry, err := BuildDerecognitionJournal(in, uuid.New(), accounts)
	if err != nil || !journalEntryBalanced(entry.Lines) || entry.ID != types.JournalEntryID(in.EventID) ||
		entry.SourceModule != "ifrs9" || entry.ReferenceID != in.EventID.String() {
		t.Fatalf("partial-transfer journal = %+v, err=%v", entry, err)
	}

	in.EventID = uuid.New()
	in.TransferConclusion = TransferNoDerecognition
	in.DerecognizedFairValue = decimal.Zero
	in.RetainedFairValue = decimal.Zero
	in.ConsiderationReceived = decimal.NewFromInt(200)
	retained, err := EvaluateDerecognition(in)
	if err != nil || retained.Derecognized || !retained.ConsiderationLiability.Equal(decimal.NewFromInt(200)) ||
		!retained.RetainedGross.Equal(in.GrossCarryingAmount) || !retained.RetainedLossAllowance.Equal(in.LossAllowance) {
		t.Fatalf("no-derecognition result = %+v, err=%v", retained, err)
	}
	entry, err = BuildDerecognitionJournal(in, uuid.New(), accounts)
	if err != nil || !journalEntryBalanced(entry.Lines) || len(entry.Lines) != 2 {
		t.Fatalf("retained-asset consideration journal = %+v, err=%v", entry, err)
	}

	in = r2DerecognitionInput()
	in.Kind = DerecognitionModification
	in.SubstantialModAssessed = true
	in.SubstantialMod = true
	in.ModifiedPresentValue = decimal.NewFromInt(1100)
	entry, err = BuildDerecognitionJournal(in, uuid.New(), accounts)
	if err != nil || !journalEntryBalanced(entry.Lines) {
		t.Fatalf("substantial-modification journal = %+v, err=%v", entry, err)
	}

	in = r2DerecognitionInput()
	in.Kind = DerecognitionWriteOff
	entry, err = BuildDerecognitionJournal(in, uuid.New(), accounts)
	if err != nil || !journalEntryBalanced(entry.Lines) {
		t.Fatalf("write-off journal = %+v, err=%v", entry, err)
	}
}

func TestR2EvaluateDerecognitionRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*DerecognitionInput)
		want   string
	}{
		{name: "missing instrument", mutate: func(in *DerecognitionInput) { in.InstrumentID = uuid.Nil }, want: "instrument id"},
		{name: "missing event", mutate: func(in *DerecognitionInput) { in.EventID = uuid.Nil }, want: "event id"},
		{name: "missing currency", mutate: func(in *DerecognitionInput) { in.Currency = " " }, want: "currency"},
		{name: "missing effective date", mutate: func(in *DerecognitionInput) { in.EffectiveDate = time.Time{} }, want: "effective date"},
		{name: "missing evidence", mutate: func(in *DerecognitionInput) { in.HostEvidenceReference = "" }, want: "evidence reference"},
		{name: "negative gross", mutate: func(in *DerecognitionInput) {
			in.GrossCarryingAmount = decimal.NewFromInt(-1)
		}, want: "non-negative"},
		{name: "negative allowance", mutate: func(in *DerecognitionInput) {
			in.LossAllowance = decimal.NewFromInt(-1)
		}, want: "non-negative"},
		{name: "allowance exceeds gross", mutate: func(in *DerecognitionInput) {
			in.LossAllowance = decimal.NewFromInt(1001)
		}, want: "allowance cannot exceed"},
		{name: "unsupported kind", mutate: func(in *DerecognitionInput) { in.Kind = "unknown" }, want: "unsupported derecognition kind"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := r2DerecognitionInput()
			test.mutate(&input)
			_, err := EvaluateDerecognition(input)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("EvaluateDerecognition error = %v, want message containing %q", err, test.want)
			}
		})
	}
}
