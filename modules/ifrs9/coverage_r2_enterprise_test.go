package ifrs9

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func r2DerecognitionInput() DerecognitionInput {
	return DerecognitionInput{
		InstrumentID:          uuid.New(),
		Kind:                  DerecognitionTransfer,
		GrossCarryingAmount:   decimal.NewFromInt(1000),
		LossAllowance:         decimal.NewFromInt(50),
		ConsiderationReceived: decimal.NewFromInt(900),
		Currency:              "USD",
		EffectiveDate:         time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
		HostEvidenceReference: "R2-TRANSFER-01",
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
	substantial.ModifiedPresentValue = decimal.NewFromInt(1100)
	substantialMod, err := EvaluateDerecognition(substantial)
	if err != nil {
		t.Fatal(err)
	}
	if !substantialMod.Derecognized || !substantialMod.DerecognitionGainLoss.Equal(decimal.NewFromInt(100)) ||
		!substantialMod.AllowanceReleased.IsZero() {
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
		!writeOffResult.AllowanceReleased.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("write-off result = %+v", writeOffResult)
	}

	overReserved := writeOff
	overReserved.GrossCarryingAmount = decimal.NewFromInt(100)
	overReserved.LossAllowance = decimal.NewFromInt(250)
	clamped, err := EvaluateDerecognition(overReserved)
	if err != nil {
		t.Fatal(err)
	}
	if !clamped.DerecognitionGainLoss.IsZero() || !clamped.NetCarryingAmount.Equal(decimal.NewFromInt(-150)) {
		t.Fatalf("clamped write-off = %+v", clamped)
	}
}

func TestR2EvaluateDerecognitionRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*DerecognitionInput)
		want   string
	}{
		{name: "missing instrument", mutate: func(in *DerecognitionInput) { in.InstrumentID = uuid.Nil }, want: "instrument id"},
		{name: "missing currency", mutate: func(in *DerecognitionInput) { in.Currency = " " }, want: "currency"},
		{name: "missing effective date", mutate: func(in *DerecognitionInput) { in.EffectiveDate = time.Time{} }, want: "effective date"},
		{name: "missing evidence", mutate: func(in *DerecognitionInput) { in.HostEvidenceReference = "" }, want: "evidence reference"},
		{name: "negative gross", mutate: func(in *DerecognitionInput) {
			in.GrossCarryingAmount = decimal.NewFromInt(-1)
		}, want: "non-negative"},
		{name: "negative allowance", mutate: func(in *DerecognitionInput) {
			in.LossAllowance = decimal.NewFromInt(-1)
		}, want: "non-negative"},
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
