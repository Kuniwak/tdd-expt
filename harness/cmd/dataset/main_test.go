package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_shouldWriteTheResendsWhenAsked(t *testing.T) {
	// setup: one record truncated while a turn that ended with an error was
	// being sent again (DR-114)
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair1", "attempt1", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	turns := `{"Stage":2,"Turn":{"SessionID":"s","Error":"api_error: overloaded"}}` + "\n"
	if err := os.WriteFile(filepath.Join(rec, "turns.jsonl"), []byte(turns+turns), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), []byte(`{"summary":{"Outcome":1},"error":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder

	// execute
	err := run(&b, runs, true, true)

	// assert
	if err != nil || b.String() != "kind\tgroup\tturns\ttruncated\napi_error: overloaded\tboth\t2\t1\n" {
		t.Errorf("got %q, %v", b.String(), err)
	}
}
