package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_shouldWriteTheUnrecoveredTurnsWhenAsked(t *testing.T) {
	// setup: one record stopped by a turn that resending did not recover
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair1", "attempt1", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	summary := `{"summary":{},"error":"trial: turn at stage 2 ended without completing 4 times in a row (api_error: overloaded)"}`
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), []byte(summary), 0o644); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder

	// execute
	err := run(&b, runs, true, true)

	// assert
	if err != nil || b.String() != "kind\tgroup\tcount\napi_error: overloaded\tboth\t1\n" {
		t.Errorf("got %q, %v", b.String(), err)
	}
}
