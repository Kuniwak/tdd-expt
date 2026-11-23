package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// record writes a record at runs/pair3/attempt1/<name> whose summary.json
// holds the harness error msg, with "REC" replaced by the record's path.
func record(t *testing.T, name, msg string) string {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "runs", "pair3", "attempt1", name)
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"summary": map[string]any{"Outcome": 0}, "error": strings.ReplaceAll(msg, "REC", rec)})
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestReport_shouldGiveTheReasonOfAHarnessFaultWithoutTheGroup(t *testing.T) {
	cases := map[string]struct{ name, msg, want string }{
		"the probe baseline of a record before the fix": {"T",
			"probe: differs from /h/harness/env/probe-baseline-T.json: files",
			"harness probe: differs from /h/harness/env/probe-baseline-<group>.json: files"},
		"the record's path in the old layout": {"C",
			"stage 3: scoring container: docker run -v REC/scoring/3-1/subject:/subject: exit status 125",
			"harness stage 3: scoring container: docker run -v <record>/scoring/3-1/subject:/subject: exit status 125"},
		"another form of the record's path in the old layout": {"T",
			"open ../runs/pilot/pair3/attempt1/T/turns.jsonl: no space left on device",
			"harness open <record>/turns.jsonl: no space left on device"},
		"the record's path in the new layout": {"0a1b2c3d4e5f",
			"environment: REC/claude-home: exists",
			"harness environment: <record>/claude-home: exists"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// setup
			rec := record(t, tc.name, tc.msg)

			// execute
			got := report(rec)

			// assert
			if got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestReport_shouldGiveTheClassOfATrialWithoutAFault(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "runs", "pair3", "attempt1", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), []byte(`{"summary":{"Outcome":0},"error":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := report(rec); got != "none completed" {
		t.Errorf("want none completed, got %q", got)
	}
}

func TestReport_shouldNotGiveAHarnessFaultForATruncationWhileResending(t *testing.T) {
	// setup: pairs.sh redoes a pair only for the class "harness" (DR-114)
	rec := filepath.Join(t.TempDir(), "runs", "pair3", "attempt1", "0a1b2c3d4e5f")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), []byte(`{"summary":{"Outcome":1,"TruncatedAtError":true},"error":""}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got := report(rec)

	// assert
	if got != "agent truncated while resending a turn that ended with an error" {
		t.Errorf("got %q", got)
	}
}
