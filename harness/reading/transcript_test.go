package reading_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/reading"
)

func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadCalls_shouldReadTheMainAgentsCallsWithTheirCompactionsBefore(t *testing.T) {
	p := writeTranscript(t,
		`{"type":"system","subtype":"init"}`,
		`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"tool_use","id":"r1","name":"Read","input":{"file_path":"/home/dev/work/src/a.ts","offset":10,"limit":20}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"r1","content":"x"}]}}`,
		`{"type":"system","subtype":"compact_boundary"}`,
		`{"type":"system","subtype":"compact_boundary","parent_tool_use_id":"t9"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"hi"},{"type":"tool_use","id":"e1","name":"Edit","input":{"file_path":"/home/dev/work/src/a.ts","old_string":"a","new_string":"b"}}]}}`,
		`{"type":"assistant","parent_tool_use_id":"t9","message":{"content":[{"type":"tool_use","id":"s1","name":"Read","input":{"file_path":"/home/dev/work/src/b.ts"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"r2","name":"Read","input":{"file_path":"/home/dev/work/src/b.ts"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"r2","is_error":true,"content":[{"type":"text","text":"no such file"}]}]}}`,
		`not json`,
	)

	// execute
	calls, err := reading.ReadCalls(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("want the 3 calls of the main agent, got %+v", calls)
	}
	if c := calls["r1"]; c.Name != "Read" || c.Path != "src/a.ts" || c.Offset != 10 || c.Limit != 20 || c.Compactions != 0 || c.Failed {
		t.Errorf("r1: got %+v", c)
	}
	if c := calls["e1"]; c.Name != "Edit" || c.Path != "src/a.ts" || c.Compactions != 1 {
		t.Errorf("e1: want an edit after one compaction, got %+v", c)
	}
	if c := calls["r2"]; !c.Failed || c.Limit != reading.DefaultLimit || c.Compactions != 1 {
		t.Errorf("r2: want a failed read of the default limit, got %+v", c)
	}
}

func TestWorkPath_shouldTakeThePathInsideTheWorkingDirectory(t *testing.T) {
	for in, want := range map[string]string{
		"/home/dev/work/src/a.ts":         "src/a.ts",
		"/home/dev/work/./src/../b.ts":    "b.ts",
		"src/a.ts":                        "src/a.ts",
		"/tmp/check.mjs":                  "",
		"/home/dev/workspace/a.ts":        "",
		"/home/dev/work":                  "",
		"":                                "",
		"/home/dev/work/../work/src/c.ts": "src/c.ts",
	} {
		if got := reading.WorkPath(in); got != want {
			t.Errorf("%q: want %q, got %q", in, want, got)
		}
	}
}
