package posting

import (
	"errors"
	"testing"
	"time"

	"github.com/osmai4603-collab/accounting_engine/internal/kernel/journal"
)

func TestValuationAdaptersDelegateToPostingRules(t *testing.T) {
	entry := newPostingTestEntry(t, "creator")
	if err := (EntryValidatorAdapter{}).ValidateDoubleEntry(&entry); err != nil {
		t.Fatalf("valid entry rejected by adapter: %v", err)
	}
	if err := (EntryValidatorAdapter{}).ValidateDoubleEntry(nil); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("nil entry error = %v, want ErrInvalidEntry", err)
	}

	entry.Status = journal.EntryPosted
	reversalDate := entry.EffectiveDate.AddDate(0, 1, 0)
	now := entry.EffectiveDate.Add(2 * time.Hour)
	reversal, err := (ReversalBuilderAdapter{}).BuildReversalAt(entry, reversalDate, "reverser", "correction", now)
	if err != nil {
		t.Fatalf("BuildReversalAt: %v", err)
	}
	if reversal.ReversalOfID == nil || *reversal.ReversalOfID != entry.ID {
		t.Fatalf("reversal link = %v, want %s", reversal.ReversalOfID, entry.ID)
	}
	if _, err := (ReversalBuilderAdapter{}).BuildReversalAt(entry, reversalDate, "  ", "correction", now); !errors.Is(err, ErrReversalActorRequired) {
		t.Fatalf("blank actor error = %v, want ErrReversalActorRequired", err)
	}
}
