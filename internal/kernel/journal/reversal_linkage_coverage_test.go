package journal

import (
	"errors"
	"testing"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
)

func TestValidateReversalLinkageMutationBranches(t *testing.T) {
	original := postedSampleEntry()
	reversalID := types.NewJournalEntryID()
	original.Status = EntryReversed
	original.ReversedByID = &reversalID

	reversal := postedSampleEntry()
	reversal.ID = reversalID
	reversal.CompanyID = original.CompanyID
	reversal.Status = EntryPosted
	reversal.Classification = EntryClassReversing
	reversal.ReversalOfID = &original.ID
	reversal.ReversedByID = nil

	if err := ValidateReversalLinkage(original, reversal); err != nil {
		t.Fatalf("valid linkage rejected: %v", err)
	}

	otherReversalID := types.NewJournalEntryID()
	otherCompanyID := types.NewCompanyID()
	tests := []struct {
		name   string
		mutate func(*JournalEntry, *JournalEntry)
	}{
		{"zero original id", func(o, _ *JournalEntry) { o.ID = types.JournalEntryID{} }},
		{"zero reversal id", func(_, r *JournalEntry) { r.ID = types.JournalEntryID{} }},
		{"self reference", func(o, r *JournalEntry) { r.ID = o.ID }},
		{"missing company", func(o, _ *JournalEntry) { o.CompanyID = types.CompanyID{} }},
		{"company mismatch", func(_, r *JournalEntry) { r.CompanyID = otherCompanyID }},
		{"invalid status", func(_, r *JournalEntry) { r.Status = EntryStatus("bogus") }},
		{"wrong classification", func(_, r *JournalEntry) { r.Classification = EntryClassRegular }},
		{"original linked elsewhere", func(o, _ *JournalEntry) {
			o.Status = EntryPosted
			o.ReversedByID = &otherReversalID
		}},
		{"reversal itself reversed", func(_, r *JournalEntry) { r.ReversedByID = &otherReversalID }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mutatedOriginal, mutatedReversal := original, reversal
			tc.mutate(&mutatedOriginal, &mutatedReversal)
			if err := ValidateReversalLinkage(mutatedOriginal, mutatedReversal); !errors.Is(err, ErrInvalidReversalLinkage) {
				t.Fatalf("%s error = %v, want ErrInvalidReversalLinkage", tc.name, err)
			}
		})
	}
}
