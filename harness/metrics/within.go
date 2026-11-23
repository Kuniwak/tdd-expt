package metrics

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// Hunk is one hunk of a diff without context lines (git diff -U0). A hunk
// with OldCount 0 inserts after old line OldStart.
type Hunk struct{ OldStart, OldCount, NewStart, NewCount int }

// Tracker follows the lines of the body files at the start of a stage
// through the snapshots of the stage, and counts the start lines removed or
// changed at least once (G2 as DR-108 revised it). A restored line is a new
// line and is not followed again.
type Tracker struct {
	pos      map[string][]int // current line of each start line; 0 once reworked
	lines    int
	reworked int
}

// NewTracker follows files with the given numbers of lines.
func NewTracker(lines map[string]int) *Tracker {
	t := &Tracker{pos: map[string][]int{}}
	for p, n := range lines {
		ps := make([]int, n)
		for i := range ps {
			ps[i] = i + 1
		}
		t.pos[p] = ps
		t.lines += n
	}
	return t
}

// Apply moves the start lines of path through one diff of it.
func (t *Tracker) Apply(path string, hunks []Hunk) {
	ps := t.pos[path]
	for i, p := range ps {
		if p == 0 {
			continue
		}
		shift, hit := 0, false
		for _, h := range hunks {
			if h.OldCount > 0 && h.OldStart <= p && p < h.OldStart+h.OldCount {
				hit = true
				break
			}
			if (h.OldCount > 0 && h.OldStart+h.OldCount <= p) || (h.OldCount == 0 && h.OldStart < p) {
				shift += h.NewCount - h.OldCount
			}
		}
		if hit {
			ps[i] = 0
			t.reworked++
			continue
		}
		ps[i] = p + shift
	}
}

// Delete counts the start lines left in a deleted file as reworked.
func (t *Tracker) Delete(path string) {
	for i, p := range t.pos[path] {
		if p != 0 {
			t.pos[path][i] = 0
			t.reworked++
		}
	}
}

// Reworked is the number of start lines removed or changed so far, and
// Lines the number of start lines.
func (t *Tracker) Reworked() int { return t.reworked }
func (t *Tracker) Lines() int    { return t.lines }

var diffHeader = regexp.MustCompile(`^diff --git a/(.*) b/(.*)$`)

// ParseDiff splits the output of git diff -U0 --no-renames into the hunks of
// each file and the files the diff deletes.
func ParseDiff(out string) (map[string][]Hunk, map[string]bool) {
	hunks, deleted := map[string][]Hunk{}, map[string]bool{}
	cur := ""
	for _, line := range strings.Split(out, "\n") {
		if m := diffHeader.FindStringSubmatch(line); m != nil {
			cur = m[1]
			continue
		}
		if line == "+++ /dev/null" {
			deleted[cur] = true
			continue
		}
		if m := hunk.FindStringSubmatch(line); m != nil && cur != "" {
			hunks[cur] = append(hunks[cur], Hunk{OldStart: atoi(m[1]), OldCount: count(m[2]), NewStart: atoi(m[3]), NewCount: count(m[4])})
		}
	}
	return hunks, deleted
}

var branchSwitch = regexp.MustCompile(`(^|[;&|(\s])git\s+(-C\s+\S+\s+)?(checkout|switch)\b`)

// IsBranchSwitch reports whether a Bash command runs git checkout or git
// switch (which also restores files: both are counted alike, DR-108).
func IsBranchSwitch(command string) bool { return branchSwitch.MatchString(command) }

// WithinStage is the rework of one stage counted through its snapshots.
type WithinStage struct {
	Stage int
	// Lines is the number of lines of the body files (compliance.BodyFiles)
	// at the stage start, the last snapshot before the stage; Reworked how
	// many of them a snapshot of the stage removed or changed at least once.
	Lines, Reworked int
	// BranchSwitches counts the tool calls of the stage whose Bash command
	// runs git checkout or git switch (a note next to the rate).
	BranchSwitches int
}

// Share is Reworked over Lines; NaN without start lines (stage 1).
func (w WithinStage) Share() float64 {
	if w.Lines == 0 {
		return math.NaN()
	}
	return float64(w.Reworked) / float64(w.Lines)
}

// WithinStageRework walks the snapshots in order and returns the rework of
// every stage that has a snapshot. commands maps tool call ids to their
// Bash commands.
func WithinStageRework(snaps compliance.Snapshots, ordered []compliance.Snapshot, turns []compliance.Turn, commands map[string]string) ([]WithinStage, error) {
	ids, err := snaps.Commits()
	if err != nil {
		return nil, err
	}
	callOf := map[string]string{}
	for id, c := range ids {
		callOf[c] = id
	}
	var out []WithinStage
	prev := "" // the commit before the current snapshot; "" is the empty tree
	var tr *Tracker
	var paths []string
	for _, s := range ordered {
		k := turns[s.Turn].Stage
		if len(out) == 0 || out[len(out)-1].Stage != k {
			if tr != nil {
				out[len(out)-1].Lines, out[len(out)-1].Reworked = tr.Lines(), tr.Reworked()
			}
			lines := map[string]int{}
			paths = nil
			if prev != "" {
				for p := range compliance.BodyFiles(func(p string) (string, bool) { return snaps.File(prev, p) }) {
					src, _ := snaps.File(prev, p)
					lines[p] = lineCount(src)
					paths = append(paths, p)
				}
			}
			sort.Strings(paths)
			tr = NewTracker(lines)
			out = append(out, WithinStage{Stage: k})
		}
		if IsBranchSwitch(commands[callOf[s.Commit]]) {
			out[len(out)-1].BranchSwitches++
		}
		if prev != "" && len(paths) > 0 {
			args := append([]string{"diff", "-U0", "--no-renames", "--no-color", prev, s.Commit, "--"}, paths...)
			diff, err := snapsGit(snaps, args...)
			if err != nil {
				return nil, err
			}
			hunks, deleted := ParseDiff(diff)
			for _, p := range paths {
				if deleted[p] {
					tr.Delete(p)
				} else if h := hunks[p]; len(h) > 0 {
					tr.Apply(p, h)
				}
			}
		}
		prev = s.Commit
	}
	if tr != nil {
		out[len(out)-1].Lines, out[len(out)-1].Reworked = tr.Lines(), tr.Reworked()
	}
	return out, nil
}

func lineCount(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func snapsGit(s compliance.Snapshots, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"--git-dir", s.GitDir}, args...)...).Output()
	return string(out), err
}

// ReworkWithinRecord computes WithinStageRework for a trial record from its
// snapshot repository (harness/snap.git), turns.jsonl and transcript.jsonl,
// by stage. ok is false when the record has no snapshot repository.
func ReworkWithinRecord(rec string) (byStage map[int]WithinStage, ok bool, err error) {
	gitDir := filepath.Join(rec, "harness", "snap.git")
	if _, err := os.Stat(gitDir); err != nil {
		return nil, false, nil
	}
	turns, err := compliance.ReadTurns(filepath.Join(rec, "turns.jsonl"))
	if err != nil {
		return nil, true, err
	}
	calls, err := compliance.ReadTranscript(filepath.Join(rec, "transcript.jsonl"))
	if err != nil {
		return nil, true, err
	}
	commands := map[string]string{}
	for _, c := range calls {
		commands[c.ID] = c.Command
	}
	snaps := compliance.Snapshots{GitDir: gitDir}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		return nil, true, err
	}
	rows, err := WithinStageRework(snaps, ordered, turns, commands)
	if err != nil {
		return nil, true, err
	}
	byStage = map[int]WithinStage{}
	for _, w := range rows {
		byStage[w.Stage] = w
	}
	return byStage, true, nil
}
