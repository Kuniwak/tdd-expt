package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// assistant is a stream-json assistant event whose API call took ctx
// tokens of input; parent is the tool use of a subagent ("" for the main
// agent).
func assistant(ctx int64, parent string) string {
	p := "null"
	if parent != "" {
		p = fmt.Sprintf("%q", parent)
	}
	return fmt.Sprintf(`{"type":"assistant","parent_tool_use_id":%s,"message":{"usage":{"input_tokens":%d,"cache_read_input_tokens":0,"cache_creation_input_tokens":0},"content":[]}}`, p, ctx)
}

func TestScanTranscript_shouldNotCountTheFallOfTheContextAfterACompactionEvent(t *testing.T) {
	// setup: the shape of Claude Code's automatic compaction
	tr := strings.Join([]string{
		`{"type":"system","subtype":"init"}`,
		assistant(120000, ""),
		`{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"auto","pre_tokens":120000}}`,
		assistant(20000, ""),
		`{"type":"result"}`,
	}, "\n")

	// execute
	got, err := scanTranscript(strings.NewReader(tr))

	// assert
	if err != nil || got.compactions != 1 || got.drops != 0 {
		t.Errorf("got %+v, %v; want 1 compaction and no drop", got, err)
	}
}

func TestScanTranscript_shouldCountAFallOfTheContextWithoutACompactionEvent(t *testing.T) {
	// setup: the context falls to a sixth with an event of another shape
	tr := strings.Join([]string{
		`{"type":"system","subtype":"init"}`,
		assistant(120000, ""),
		`{"type":"system","subtype":"context_summary"}`,
		assistant(20000, ""),
		assistant(30000, ""),
		`{"type":"result"}`,
	}, "\n")

	// execute
	got, err := scanTranscript(strings.NewReader(tr))

	// assert: one drop (the growth after it is not another), the subtype kept
	if err != nil || got.compactions != 0 || got.drops != 1 || got.subtypes["context_summary"] != 1 || got.subtypes["init"] != 0 {
		t.Errorf("got %+v, %v; want no compaction, 1 drop and the subtype", got, err)
	}
}

func TestScanTranscript_shouldLeaveOutAMessageClaudeCodeMadeWithoutAnAPICall(t *testing.T) {
	// setup: Claude Code ends with a message of its own (model <synthetic>),
	// whose usage is all 0
	tr := strings.Join([]string{
		assistant(120000, ""),
		assistant(0, ""),
		`{"type":"result"}`,
	}, "\n")

	// execute
	got, err := scanTranscript(strings.NewReader(tr))

	// assert
	if err != nil || got.drops != 0 || len(got.contexts) != 1 || got.contexts[0] != 120000 {
		t.Errorf("got %+v, %v; want no drop and the context of the API call", got, err)
	}
}

func TestScanTranscript_shouldLeaveOutTheSubagentsContext(t *testing.T) {
	// setup: a subagent's API calls start from a small context of their own
	tr := strings.Join([]string{
		assistant(120000, ""),
		assistant(5000, "toolu_1"),
		assistant(125000, ""),
	}, "\n")

	// execute
	got, err := scanTranscript(strings.NewReader(tr))

	// assert
	if err != nil || got.drops != 0 {
		t.Errorf("got %+v, %v; want no drop", got, err)
	}
}

func TestCompactionLines_shouldTellNoCompactionFromAnUncountedShape(t *testing.T) {
	// setup: no compaction event in both; a fall of the context only in the second
	none := pooled{trials: 4}
	uncounted := pooled{trials: 4, drops: 2, dropTrials: 1, subtypes: map[string]int{"context_summary": 2, "status": 1}}

	// execute
	a, b := compactionLines(none), compactionLines(uncounted)

	// assert
	if !strings.Contains(a, "automatic compactions: 0") || strings.Contains(a, "note:") || !strings.Contains(a, "no fall of the context") {
		t.Errorf("got %q", a)
	}
	if !strings.Contains(b, "automatic compactions: 0") || !strings.Contains(b, "note:") || !strings.Contains(b, "2 time(s) in 1 trial(s)") ||
		!strings.Contains(b, "context_summary 2") || !strings.Contains(b, "status 1") {
		t.Errorf("got %q", b)
	}
}

// capturedCompaction is the stream-json of a short session in which Claude
// Code compacted automatically, captured before the freeze
// (docs/pilot-runbook.md, preparation step 7; assumption G86).
const capturedCompaction = "testdata/compact-auto.jsonl"

func TestScanTranscript_shouldCountTheCapturedAutomaticCompaction(t *testing.T) {
	// setup
	f, err := os.Open(capturedCompaction)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("no captured compaction yet: capture it before the freeze (docs/pilot-runbook.md, preparation step 7)")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// execute
	got, err := scanTranscript(f)
	turns, _, cerr := compliance.Compactions(capturedCompaction)

	// assert: observe and compliance count it, and the context does not fall unexplained
	if err != nil || cerr != nil || got.compactions == 0 || len(turns) != got.compactions || got.drops != 0 {
		t.Errorf("got %+v, %v; compliance %v, %v; want the compactions counted alike and no unexplained drop", got, err, turns, cerr)
	}
}

func TestAdd_shouldPoolTheFallsOfTheContextAndTheSubtypesOverTrials(t *testing.T) {
	// setup: two records; the context falls twice in the first, not in the second
	var r pooled
	records := []string{
		strings.Join([]string{assistant(100000, ""), assistant(10000, ""), `{"type":"system","subtype":"status"}`, assistant(100000, ""), assistant(10000, "")}, "\n"),
		strings.Join([]string{assistant(10000, ""), `{"type":"system","subtype":"status"}`, assistant(20000, "")}, "\n"),
	}
	for i, tr := range records {
		rec := filepath.Join(t.TempDir(), fmt.Sprint(i))
		for _, name := range []string{"npm-proxy.log", filepath.Join("harness", "hook-times.tsv"), "turns.jsonl", "usage.jsonl"} {
			writeRecordFile(t, filepath.Join(rec, name), "")
		}
		writeRecordFile(t, filepath.Join(rec, "transcript.jsonl"), tr)

		// execute
		if err := r.add(rec, "pair1/attempt1"); err != nil {
			t.Fatal(err)
		}
	}

	// assert
	if r.drops != 2 || r.dropTrials != 1 || r.subtypes["status"] != 2 || r.trials != 2 {
		t.Errorf("got %+v; want 2 drops in 1 trial and the status events of both", r)
	}
}

func writeRecordFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
