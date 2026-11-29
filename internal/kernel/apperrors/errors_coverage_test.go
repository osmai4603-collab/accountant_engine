package apperrors

import (
	"errors"
	"testing"
)

func TestCodedErrorGettersExposeCodeAndCategory(t *testing.T) {
	cause := errors.New("cause")
	err := NewCategorized("ERR_GETTERS", CategoryConcurrency, true, "message", cause)

	if got := err.ErrorCode(); got != "ERR_GETTERS" {
		t.Fatalf("ErrorCode() = %q, want %q", got, "ERR_GETTERS")
	}
	if got := err.ErrorCategory(); got != CategoryConcurrency {
		t.Fatalf("ErrorCategory() = %q, want %q", got, CategoryConcurrency)
	}
	if got := CategoryOf(err); got != err.ErrorCategory() {
		t.Fatalf("CategoryOf(err) = %q, want ErrorCategory() %q", got, err.ErrorCategory())
	}
}
