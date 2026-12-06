package tool

import (
	"testing"
	"time"
)

func TestFetchLimitDefaults(t *testing.T) {
	if got := fetchTimeout(0); got != 30*time.Second {
		t.Fatalf("default fetch timeout = %v, want 30s", got)
	}
	if got := fetchTimeout(5000); got != 5*time.Second {
		t.Fatalf("configured fetch timeout = %v, want 5s", got)
	}
	if got := fetchMaxOutput(0); got != 200000 {
		t.Fatalf("default fetch output cap = %d, want 200000", got)
	}
	if got := fetchMaxOutput(1234); got != 1234 {
		t.Fatalf("configured fetch output cap = %d, want 1234", got)
	}
}
