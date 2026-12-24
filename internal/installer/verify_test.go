package installer

import (
	"bytes"
	"errors"
	"testing"
)

// A tree that is not a gogogo checkout must be refused with the missing gate
// marker named, not silently reported green.
func TestVerifyRejectsNonCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var out bytes.Buffer
	err := Verify(t.Context(), dir, &out)
	var exit *ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("Verify on a non-checkout = %v, want *ExitError", err)
	}
	if exit.code != 1 {
		t.Errorf("exit code = %d, want 1", exit.code)
	}
}

func TestVerifyRejectsMissingDir(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := Verify(t.Context(), "", &out); err == nil {
		t.Fatal("Verify with no dir = nil, want error")
	}
}
