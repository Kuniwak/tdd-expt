package reading_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/reading"
)

// snapRepo builds a snapshot repository as the hook writes it: one commit
// per tool call, its subject the tool call id and the tool.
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

// snap writes the files ("" deletes one) and commits a snapshot.
func (r snapRepo) snap(id string, files map[string]string) {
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
	r.git("commit", "-q", "--allow-empty", "-m", id+" Tool")
}

const (
	index  = "import { a } from './a';\nexport const x = 1;\nexport const y = a;\nexport {};\n"
	aLines = "export const a = 1;\nconst b = 2;\nconst c = 3;\nconst d = 4;\nconst e = 5;\nconst f = 6;\n"
)

// fixture is two stages. Stage 1: the agent writes src/index.ts (4 lines,
// importing ./a), then a command writes src/a.ts (6 lines) and a test file.
// Stage 2: the agent reads lines 1..3 of a.ts, greps, edits line 2 of
// index.ts (7 of the 10 body lines seen), then after a compaction edits
// a.ts (nothing seen).
func fixture(t *testing.T, r snapRepo) ([]compliance.Turn, map[string]reading.Call) {
	r.snap("c1", map[string]string{"src/index.ts": index})
	r.snap("c2", map[string]string{"src/a.ts": aLines, "src/a.test.ts": "import 'node:test';\n"})
	r.snap("c3", nil)
	r.snap("c4", nil)
	r.snap("c5", map[string]string{"src/index.ts": strings.Replace(index, "x = 1", "x = 2", 1)})
	r.snap("c6", map[string]string{"src/a.ts": aLines + "const g = 7;\n"})
	turns := []compliance.Turn{
		{Stage: 1, ToolCalls: map[string]bool{"c1": true, "c2": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c3": true, "c4": true, "c5": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c6": true}},
	}
	calls := map[string]reading.Call{
		"c1": {Name: "Write", Path: "src/index.ts"},
		"c2": {Name: "Bash"},
		"c3": {Name: "Read", Path: "src/a.ts", Offset: 1, Limit: 3},
		"c4": {Name: "Grep"},
		"c5": {Name: "Edit", Path: "src/index.ts"},
		"c6": {Name: "Edit", Path: "src/a.ts", Compactions: 1},
	}
	return turns, calls
}

func TestMeasure_shouldTakeTheShareOfTheBodySeenAtEachBodyEdit(t *testing.T) {
	r := snapRepo{t, t.TempDir()}
	r.git("init", "-q")
	turns, calls := fixture(t, r)
	snaps := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := reading.Measure(snaps, ordered, turns, calls)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want stages 1 and 2, got %+v", got)
	}
	// stage 1: no body before the first edit; index.ts (written) is all
	// seen when a.ts is added
	if s := got[0]; s.Stage != 1 || s.Edits != 2 || !math.IsNaN(s.First) || s.Mean != 1 || s.Shares != 1 {
		t.Errorf("stage 1: got %+v", s)
	}
	if s := got[1]; s.Stage != 2 || s.Edits != 2 || s.BodyLines != 10 || s.ReadLines != 7 || s.First != 0.7 || s.Mean != 0.35 || s.Shares != 2 || s.Greps != 1 || s.Compactions != 1 {
		t.Errorf("stage 2: got %+v", s)
	}
}

func TestMeasure_shouldNotCountTheWritesOfOtherCallsOrFailedReads(t *testing.T) {
	// setup: a call outside the main agent (a subagent's) writes index.ts,
	// a failed read of it, then the agent deletes a.ts, a body file
	r := snapRepo{t, t.TempDir()}
	r.git("init", "-q")
	r.snap("c1", map[string]string{"src/index.ts": index, "src/a.ts": aLines})
	r.snap("c2", nil)
	r.snap("c3", map[string]string{"src/a.ts": ""})
	r.snap("c4", map[string]string{"src/index.ts": index + "// end\n"})
	turns := []compliance.Turn{{Stage: 3, ToolCalls: map[string]bool{"c1": true, "c2": true, "c3": true, "c4": true}}}
	calls := map[string]reading.Call{
		"c2": {Name: "Read", Path: "src/index.ts", Offset: 1, Limit: 2000, Failed: true},
		"c3": {Name: "Bash"},
		"c4": {Name: "Write", Path: "src/index.ts", Failed: true},
	}
	snaps := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := reading.Measure(snaps, ordered, turns, calls)

	// assert: the edits c3 (0 of 10 seen) and c4 (0 of 4 seen after the
	// deletion); c1 had no body before it
	if err != nil {
		t.Fatal(err)
	}
	if s := got[0]; s.Edits != 3 || s.Shares != 2 || !math.IsNaN(s.First) || s.Mean != 0 {
		t.Errorf("got %+v", s)
	}
}

func TestMeasure_shouldTakeTheFirstEditOfEachStageAndNoteGrepsBeforeIt(t *testing.T) {
	// setup: the agent writes the body in stage 1 and greps after its edit;
	// in stage 2 it edits twice and greps in between
	r := snapRepo{t, t.TempDir()}
	r.git("init", "-q")
	r.snap("c1", map[string]string{"src/index.ts": index, "src/a.ts": aLines})
	r.snap("c2", nil)
	r.snap("c3", map[string]string{"src/index.ts": index + "// 1\n"})
	r.snap("c4", nil)
	r.snap("c5", map[string]string{"src/index.ts": index + "// 2\n"})
	turns := []compliance.Turn{
		{Stage: 1, ToolCalls: map[string]bool{"c1": true, "c2": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c3": true, "c4": true, "c5": true}},
	}
	calls := map[string]reading.Call{
		"c1": {Name: "Bash"}, "c2": {Name: "Grep"}, "c3": {Name: "Write", Path: "src/index.ts"}, "c4": {Name: "Grep"}, "c5": {Name: "Edit", Path: "src/index.ts"},
	}
	snaps := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := reading.Measure(snaps, ordered, turns, calls)

	// assert: stage 2's first edit sees nothing of 10 lines; its second
	// sees the 5 lines of the written index.ts out of 11
	if err != nil {
		t.Fatal(err)
	}
	if s := got[0]; s.Greps != 0 || s.Edits != 1 {
		t.Errorf("stage 1: want no grep before an edit, got %+v", s)
	}
	if s := got[1]; s.Greps != 0 || s.First != 0 || s.BodyLines != 10 || s.Mean != (0+5.0/11)/2 {
		t.Errorf("stage 2: got %+v", s)
	}
}

func TestMeasure_shouldSeeTheLinesAnEditWroteAndCountEachCompactionOnce(t *testing.T) {
	// setup: a command writes index.ts (4 lines); the agent appends 2 lines
	// with an edit and edits again (2 of 6 seen); in stage 2, after a
	// second compaction, it edits once more (nothing seen)
	r := snapRepo{t, t.TempDir()}
	r.git("init", "-q")
	r.snap("c1", map[string]string{"src/index.ts": index})
	r.snap("c2", map[string]string{"src/index.ts": index + "// 1\n// 2\n"})
	r.snap("c3", map[string]string{"src/index.ts": "// 0\n" + index + "// 1\n// 2\n"})
	r.snap("c4", map[string]string{"src/index.ts": index})
	turns := []compliance.Turn{
		{Stage: 1, ToolCalls: map[string]bool{"c1": true, "c2": true, "c3": true}},
		{Stage: 2, ToolCalls: map[string]bool{"c4": true}},
	}
	calls := map[string]reading.Call{
		"c1": {Name: "Bash", Compactions: 1},
		"c2": {Name: "Edit", Path: "src/index.ts", Compactions: 1},
		"c3": {Name: "Edit", Path: "src/index.ts", Compactions: 1},
		"c4": {Name: "Edit", Path: "src/index.ts", Compactions: 2},
	}
	snaps := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := reading.Measure(snaps, ordered, turns, calls)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if s := got[0]; s.Compactions != 1 || s.Shares != 2 || s.Mean != (0+2.0/6)/2 {
		t.Errorf("stage 1: want the 2 written lines seen at the second edit, got %+v", s)
	}
	if s := got[1]; s.Compactions != 1 || s.First != 0 || s.BodyLines != 7 {
		t.Errorf("stage 2: want one more compaction and nothing seen, got %+v", s)
	}
}
