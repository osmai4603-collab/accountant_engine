package posting

import (
	"errors"
	"testing"
)

func TestRetryableErrorErrorBranchesAndUnwrap(t *testing.T) {
	cause := errors.New("downstream unavailable")
	tests := []struct {
		name string
		err  *RetryableError
		want string
	}{
		{name: "nil receiver", err: nil, want: "<nil>"},
		{name: "reason only", err: &RetryableError{Reason: "no cause"}, want: "no cause"},
		{name: "cause only", err: &RetryableError{Err: cause}, want: "downstream unavailable"},
		{name: "cause and reason", err: &RetryableError{Err: cause, Reason: "retry later"}, want: "downstream unavailable: retry later"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := (*RetryableError)(nil).Unwrap(); got != nil {
		t.Fatalf("nil receiver Unwrap() = %v, want nil", got)
	}
	if got := (&RetryableError{Err: cause}).Unwrap(); !errors.Is(got, cause) {
		t.Fatalf("Unwrap() = %v, want %v", got, cause)
	}
}
