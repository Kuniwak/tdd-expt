package reading_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/reading"
)

func TestRecord_shouldReadTheSnapshotsTurnsAndTranscriptOfARecord(t *testing.T) {
	// setup: a record with harness/snap.git, turns.jsonl and transcript.jsonl
	rec := t.TempDir()
	r := snapRepo{t, filepath.Join(rec, "work")}
	_ = os.MkdirAll(r.dir, 0o755)
	_ = os.MkdirAll(filepath.Join(rec, "harness"), 0o755)
	r.git("init", "-q", "--separate-git-dir", filepath.Join(rec, "harness", "snap.git"))
	r.snap("c1", map[string]string{"src/index.ts": index})
	r.snap("c2", nil)
	r.snap("c3", map[string]string{"src/index.ts": index + "// x\n"})
	turns := `{"Stage":1,"Turn":{"ToolCalls":[{"ID":"c1"}]}}` + "\n" + `{"Stage":2,"Turn":{"ToolCalls":[{"ID":"c2"},{"ID":"c3"}]}}` + "\n"
	transcript := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c2","name":"Read","input":{"file_path":"/home/dev/work/src/index.ts","limit":3}}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(rec, "turns.jsonl"), []byte(turns), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, ok, err := reading.Record(rec)

	// assert: stage 2 edits after reading 3 of the 4 lines
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if len(got) != 2 || got[1].Stage != 2 || got[1].First != 0.75 {
		t.Errorf("want 3 of 4 lines read at stage 2, got %+v", got)
	}
}

func TestRecord_shouldReportARecordWithoutSnapshots(t *testing.T) {
	// execute
	_, ok, err := reading.Record(t.TempDir())

	// assert
	if err != nil || ok {
		t.Errorf("want no snapshots and no error, got %v, %v", ok, err)
	}
}

func TestRecord_shouldFailWithoutTheTurns(t *testing.T) {
	// setup
	rec := t.TempDir()
	_ = os.MkdirAll(filepath.Join(rec, "harness", "snap.git"), 0o755)

	// execute
	_, ok, err := reading.Record(rec)

	// assert
	if err == nil || !ok {
		t.Errorf("want an error, got %v, %v", ok, err)
	}
}

func TestFormat_shouldWriteATSVWithNA(t *testing.T) {
	rows := []reading.Stage{
		{Stage: 1, First: math.NaN(), Mean: math.NaN(), Edits: 1},
		{Stage: 2, BodyLines: 10, ReadLines: 7, First: 0.7, Mean: 0.35, Shares: 2, Edits: 3, Compactions: 1, Greps: 4},
	}

	// execute
	got := reading.Format(rows)

	// assert
	want := "stage\tbody_lines\tread_lines\tread_first\tread_mean\tread_edits\tbody_edits\tcompactions\tgreps\n" +
		"1\t0\t0\tNA\tNA\t0\t1\t0\t0\n" +
		"2\t10\t7\t0.7\t0.35\t2\t3\t1\t4\n"
	if got != want {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
}
