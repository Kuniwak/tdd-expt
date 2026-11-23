package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// readRanges runs scripts/read-ranges.jq on a transcript and returns its
// output: the main agent's answered Read calls and how many of them showed
// the lines reading.Seen.Read assumes (from max(offset, 1), at most limit).
func readRanges(t *testing.T, transcript string) string {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	writeFile(t, path, transcript)
	out, err := exec.Command("jq", "-s", "-r", "-f", filepath.Join("..", "..", "scripts", "read-ranges.jq"), path).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestReadRangesScript_shouldCountTheReadsShowingTheAssumedLines(t *testing.T) {
	// setup: r1 reads from the start (both forms of the line numbers), r2
	// from line 5 with limit 2, r3 shows lines its offset does not explain,
	// r4 is a subagent's, r5 failed, r6 is not a Read
	tr := strings.Join([]string{
		`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"tool_use","id":"r1","name":"Read","input":{"file_path":"/w/a.ts"}},{"type":"tool_use","id":"r2","name":"Read","input":{"file_path":"/w/a.ts","offset":5,"limit":2}}]}}`,
		`{"type":"user","parent_tool_use_id":null,"message":{"content":[{"type":"tool_result","tool_use_id":"r1","content":"     1\tlet a\n     2→let b\n"},{"type":"tool_result","tool_use_id":"r2","content":[{"type":"text","text":"     5\tx\n     6\ty"}]}]}}`,
		`{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"tool_use","id":"r3","name":"Read","input":{"file_path":"/w/a.ts","offset":10,"limit":1}},{"type":"tool_use","id":"r5","name":"Read","input":{"file_path":"/w/b.ts"}},{"type":"tool_use","id":"r6","name":"Bash","input":{"command":"cat -n a.ts"}}]}}`,
		`{"type":"user","parent_tool_use_id":null,"message":{"content":[{"type":"tool_result","tool_use_id":"r3","content":"    11\tz\n    12\tw"},{"type":"tool_result","tool_use_id":"r5","is_error":true,"content":"     1\tno"},{"type":"tool_result","tool_use_id":"r6","content":"     1\tlet a"}]}}`,
		`{"type":"assistant","parent_tool_use_id":"t1","message":{"content":[{"type":"tool_use","id":"r4","name":"Read","input":{"file_path":"/w/a.ts"}}]}}`,
		`{"type":"user","parent_tool_use_id":"t1","message":{"content":[{"type":"tool_result","tool_use_id":"r4","content":"     9\tq"}]}}`,
	}, "\n")

	// execute
	got := readRanges(t, tr)

	// assert: 3 answered Reads of the main agent, 2 as assumed
	if got != "3\t2" {
		t.Errorf("got %q, want \"3\\t2\"", got)
	}
}
