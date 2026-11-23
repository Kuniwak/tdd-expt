package metrics_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

func TestTracker_shouldCountStartLinesRemovedOrChangedOnce(t *testing.T) {
	// setup: a.ts has 5 start lines. Step 1 inserts 2 lines after line 1 and
	// changes line 4; step 2 removes the lines now at 3 (an inserted line) and
	// 4 (start line 2); step 3 deletes b.ts; step 4 inserts at the top.
	tr := metrics.NewTracker(map[string]int{"a.ts": 5, "b.ts": 2})

	// execute
	tr.Apply("a.ts", []metrics.Hunk{{OldStart: 1, OldCount: 0, NewStart: 2, NewCount: 2}, {OldStart: 4, OldCount: 1, NewStart: 6, NewCount: 1}})
	tr.Apply("a.ts", []metrics.Hunk{{OldStart: 3, OldCount: 2, NewStart: 2, NewCount: 0}})
	tr.Delete("b.ts")
	tr.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 1}})

	// assert: start lines 4 (changed), 2 (removed) and both of b.ts
	if tr.Reworked() != 4 || tr.Lines() != 7 {
		t.Errorf("want 4 of 7, got %d of %d", tr.Reworked(), tr.Lines())
	}
}

func TestParseDiff_shouldSplitHunksByFileAndTellDeletions(t *testing.T) {
	out := "diff --git a/src/a.ts b/src/a.ts\nindex 1..2 100644\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -3 +3,2 @@\n-x\n+y\n+z\n@@ -7,0 +9 @@\n+w\n" +
		"diff --git a/src/b.ts b/src/b.ts\ndeleted file mode 100644\n--- a/src/b.ts\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-p\n-q\n"

	// execute
	hunks, deleted := metrics.ParseDiff(out)

	// assert
	a := hunks["src/a.ts"]
	if len(a) != 2 || a[0] != (metrics.Hunk{OldStart: 3, OldCount: 1, NewStart: 3, NewCount: 2}) || a[1] != (metrics.Hunk{OldStart: 7, OldCount: 0, NewStart: 9, NewCount: 1}) {
		t.Errorf("want two hunks of a.ts, got %+v", a)
	}
	if !deleted["src/b.ts"] || deleted["src/a.ts"] {
		t.Errorf("want b.ts deleted, got %v", deleted)
	}
}

func TestIsBranchSwitch(t *testing.T) {
	for cmd, want := range map[string]bool{
		"git checkout main": true, "cd /w && git switch -c fix": true, "git -C /w checkout HEAD -- src/a.ts": true,
		"git status": false, "npm test": false, "echo checkout": false,
	} {
		if got := metrics.IsBranchSwitch(cmd); got != want {
			t.Errorf("%q: want %v, got %v", cmd, want, got)
		}
	}
}

// snapRepo builds a snapshot repository: one commit per tool call, its
// subject the tool call id.
type snapRepo struct {
	t   *testing.T
	dir string
}

func (r snapRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return string(out)
}

func (r snapRepo) snap(id string, files map[string]string) string {
	for p, s := range files {
		full := filepath.Join(r.dir, p)
		if s == "" {
			_ = os.Remove(full)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", id+" Bash")
	return strings.TrimSpace(r.git("rev-parse", "HEAD"))
}

// G2 as DR-108 revised it: a start line changed in the middle of a stage and
// restored before its end counts, which the net rework of the stage ends
// does not see; the branch switches of the stage are counted next to it.
func TestWithinStageRework_shouldCountChangesUndoneInsideTheStage(t *testing.T) {
	// setup: stage 1 writes the body (index.ts imports lex.ts) and a test
	// file; stage 2 changes line 2 of index.ts, restores it with git
	// checkout, then appends a line to lex.ts and rewrites the test.
	r := snapRepo{t, t.TempDir()}
	r.git("init", "-q")
	index := "import { lex } from './lex';\nexport function parse(s: string) {\n  return lex(s);\n}\n"
	lex := "export function lex(s: string) {\n  return s;\n}\n"
	r.snap("c1", map[string]string{"src/index.ts": index, "src/lex.ts": lex, "test/a.test.ts": "import 'node:test';\n"})
	r.snap("c2", map[string]string{"src/index.ts": strings.Replace(index, "parse(s: string)", "parse(s: string, m?: string)", 1)})
	r.snap("c3", map[string]string{"src/index.ts": index})
	r.snap("c4", map[string]string{"src/lex.ts": lex + "export const x = 1;\n", "test/a.test.ts": "import 'node:test';\n// more\n"})
	turns := []compliance.Turn{
		{Stage: 1, ToolCalls: map[string]bool{"c1": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c2": true, "c3": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c4": true}},
	}
	snaps := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		t.Fatal(err)
	}
	commands := map[string]string{"c3": "git checkout -- src/index.ts", "c2": "sed -i s/x/y/ src/index.ts"}

	// execute
	got, err := metrics.WithinStageRework(snaps, ordered, turns, commands)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want stages 1 and 2, got %+v", got)
	}
	if got[0].Stage != 1 || got[0].Lines != 0 || !math.IsNaN(got[0].Share()) {
		t.Errorf("stage 1 starts empty: want NaN, got %+v", got[0])
	}
	if w := got[1]; w.Stage != 2 || w.Lines != 7 || w.Reworked != 1 || w.BranchSwitches != 1 || w.Share() != 1.0/7 {
		t.Errorf("stage 2: want 1 of 7 body lines and 1 switch, got %+v", w)
	}
}

func TestReworkWithinRecord_shouldReadTheSnapshotsTurnsAndCommandsOfARecord(t *testing.T) {
	// setup: a record with harness/snap.git, turns.jsonl and transcript.jsonl
	rec := t.TempDir()
	r := snapRepo{t, filepath.Join(rec, "work")}
	_ = os.MkdirAll(r.dir, 0o755)
	_ = os.MkdirAll(filepath.Join(rec, "harness"), 0o755)
	r.git("init", "-q", "--separate-git-dir", filepath.Join(rec, "harness", "snap.git"))
	r.snap("c1", map[string]string{"src/index.ts": "a\nb\n"})
	r.snap("c2", map[string]string{"src/index.ts": "a\nB\n"})
	r.snap("c3", map[string]string{"src/index.ts": "a\nb\n"})
	turns := `{"Stage":1,"Turn":{"ToolCalls":[{"ID":"c1"}]}}` + "\n" + `{"Stage":2,"Turn":{"ToolCalls":[{"ID":"c2"},{"ID":"c3"}]}}` + "\n"
	transcript := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c3","name":"Bash","input":{"command":"git switch main"}}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(rec, "turns.jsonl"), []byte(turns), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, ok, err := metrics.ReworkWithinRecord(rec)

	// assert
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if w := got[2]; w.Lines != 2 || w.Reworked != 1 || w.BranchSwitches != 1 {
		t.Errorf("want 1 of 2 lines and 1 switch at stage 2, got %+v", w)
	}
}

func TestReworkWithinRecord_shouldReportARecordWithoutSnapshots(t *testing.T) {
	// execute
	_, ok, err := metrics.ReworkWithinRecord(t.TempDir())

	// assert
	if err != nil || ok {
		t.Errorf("want no snapshots and no error, got %v, %v", ok, err)
	}
}

// The positions of the start lines after a diff decide which line a later
// diff hits: an insertion after line 1 moves lines 2..5 down by 2, and a
// change that grows line 4 into three lines moves line 5 down by 2.
func TestTracker_shouldMoveTheStartLinesByTheHunksBeforeThem(t *testing.T) {
	insert := []metrics.Hunk{{OldStart: 1, OldCount: 0, NewStart: 2, NewCount: 2}}
	grow := []metrics.Hunk{{OldStart: 4, OldCount: 1, NewStart: 4, NewCount: 3}}
	cases := []struct {
		name        string
		first, then []metrics.Hunk
		want        int
	}{
		{"the inserted lines are not start lines", insert, []metrics.Hunk{{OldStart: 2, OldCount: 2, NewStart: 1, NewCount: 0}}, 0},
		{"start line 2 is now line 4", insert, []metrics.Hunk{{OldStart: 4, OldCount: 1, NewStart: 4, NewCount: 1}}, 1},
		{"start line 1 stays at 1", insert, []metrics.Hunk{{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1}}, 1},
		{"start line 5 is now line 7", insert, []metrics.Hunk{{OldStart: 7, OldCount: 1, NewStart: 7, NewCount: 0}}, 1},
		{"line 5 moves after a grown line 4", grow, []metrics.Hunk{{OldStart: 7, OldCount: 1, NewStart: 7, NewCount: 0}}, 2},
		{"the grown lines are new", grow, []metrics.Hunk{{OldStart: 5, OldCount: 2, NewStart: 4, NewCount: 0}}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := metrics.NewTracker(map[string]int{"a.ts": 5})

			// execute
			tr.Apply("a.ts", c.first)
			tr.Apply("a.ts", c.then)

			// assert
			if tr.Reworked() != c.want {
				t.Errorf("want %d, got %d", c.want, tr.Reworked())
			}
		})
	}
}
