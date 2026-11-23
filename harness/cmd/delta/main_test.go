package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func TestReadTrials_shouldNameAMissingResultWithoutItsGroup(t *testing.T) {
	// setup: only the T trial of pair 5 has compliance.json; the error must
	// not show the record's path, whose last element is the group
	// (blinding, G42; independent audit).
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair5", "attempt2", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "compliance.json"), []byte(`{"did_tdd_plus":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := readTrials(runs, []dataset.Accepted{{Pair: "5", Type: "a", Attempt: "attempt2"}})

	// assert
	if err == nil || strings.Contains(err.Error(), "/C") || !strings.Contains(err.Error(), "pair 5 attempt2") {
		t.Errorf("want an error naming pair 5 attempt2 only, got %v", err)
	}
}
