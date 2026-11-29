package types

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestIdempotencyOperationValid(t *testing.T) {
	for _, operation := range []IdempotencyOperation{
		IdempotencyPosting,
		IdempotencyReversal,
		IdempotencyRevaluation,
	} {
		if !operation.Valid() {
			t.Fatalf("operation %q should be valid", operation)
		}
	}
	for _, operation := range []IdempotencyOperation{"", "post ", "unknown"} {
		if operation.Valid() {
			t.Fatalf("operation %q should be invalid", operation)
		}
	}
}

func TestIdempotencyScopeValidateAndString(t *testing.T) {
	companyID := NewCompanyID()
	longKey := strings.Repeat("k", 512)
	valid := IdempotencyScope{
		CompanyID: companyID,
		Operation: IdempotencyPosting,
		Key:       "  key-1  ",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid scope rejected: %v", err)
	}

	long := valid
	long.Key = longKey
	if err := long.Validate(); err != nil {
		t.Fatalf("long (non-blank) key rejected: %v", err)
	}

	for _, scope := range []IdempotencyScope{
		{},
		{CompanyID: companyID, Operation: IdempotencyPosting, Key: " \t "},
		{CompanyID: companyID, Operation: "unknown", Key: "key-1"},
	} {
		if err := scope.Validate(); !errors.Is(err, ErrIdempotencyScopeRequired) {
			t.Fatalf("scope %+v error = %v, want ErrIdempotencyScopeRequired", scope, err)
		}
	}

	want := fmt.Sprintf("company=%s|operation=post|key=key-1", companyID.String())
	if got := valid.String(); got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}
