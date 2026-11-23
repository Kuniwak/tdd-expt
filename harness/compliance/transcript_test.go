package compliance_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCompactions_shouldPlaceEachCompactionInTheTurnWhoseStreamHoldsIt(t *testing.T) {
	// setup: three turns, each a claude process that starts with an init
	// event; compactions in turn 1 and turn 2. A subagent's init and a
	// status line are not turns or compactions.
	p := writeTranscript(t,
		`{"type":"system","subtype":"init"}`,
		`{"type":"assistant","message":{"content":[]}}`,
		`{"type":"system","subtype":"init"}`,
		`{"type":"system","subtype":"init","parent_tool_use_id":"toolu_1"}`,
		`{"type":"system","subtype":"compact_boundary"}`,
		`{"type":"system","subtype":"status"}`,
		`not json`,
		`{"type":"system","subtype":"init"}`,
		`{"type":"system","subtype":"compact_boundary"}`,
	)

	// execute
	got, inits, err := compliance.Compactions(p)

	// assert
	if err != nil || inits != 3 || !slices.Equal(got, []int{1, 2}) {
		t.Errorf("want [1 2] in 3 turns, got %v in %d (%v)", got, inits, err)
	}
}

func TestReadTranscript_shouldKeepTheFileAndContentOfAWrite(t *testing.T) {
	// setup: a check script written outside the work directory, then run
	p := writeTranscript(t,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Write","input":{"file_path":"/tmp/c.mjs","content":"parse('a')"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"node /tmp/c.mjs"}}]}}`,
	)

	// execute
	got, err := compliance.ReadTranscript(p)

	// assert
	if err != nil || len(got) != 2 || got[0].FilePath != "/tmp/c.mjs" || got[0].Content != "parse('a')" || got[0].Result != "ok" || got[1].Command != "node /tmp/c.mjs" {
		t.Errorf("got %+v (%v)", got, err)
	}
}
