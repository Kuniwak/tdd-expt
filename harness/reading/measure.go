package reading

import (
	"math"
	"os/exec"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

// emptyTree is git's empty tree, the state before the first snapshot.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// Stage is the reading of the body in one stage.
type Stage struct {
	Stage int
	// BodyLines and ReadLines are the lines of the body, and those the agent
	// had seen, at the snapshot before the stage's first body edit; First
	// is their ratio, NaN without a body edit or without body lines then.
	BodyLines, ReadLines int
	First                float64
	// Mean is the mean of the ratio over the stage's body edits with body
	// lines before them (Shares of them); NaN without one.
	Mean   float64
	Shares int
	// Edits counts the body edits of the stage: the snapshots that add,
	// change or delete a file of the body before or after them (G63).
	Edits int
	// Compactions counts the automatic compactions met in the stage, and
	// Greps the Grep calls of the main agent before its first body edit
	// (neither counts as reading; notes next to the ratio).
	Compactions, Greps int
}

// writes are the tools whose input the agent wrote: the lines they change
// in their own file are seen.
var writes = map[string]bool{"Write": true, "Edit": true, "MultiEdit": true}

// Measure walks the snapshots in order and returns the reading of every
// stage that has a snapshot. calls are the main agent's calls (ReadCalls);
// a snapshot of another call changes lines without the agent seeing them.
func Measure(snaps compliance.Snapshots, ordered []compliance.Snapshot, turns []compliance.Turn, calls map[string]Call) ([]Stage, error) {
	ids, err := snaps.Commits()
	if err != nil {
		return nil, err
	}
	callOf := map[string]string{}
	for id, c := range ids {
		callOf[c] = id
	}
	var out []Stage
	var sum float64
	seen := NewSeen()
	forgotten := 0
	prev, prevBody := emptyTree, map[string]bool{}
	for _, s := range ordered {
		k := turns[s.Turn].Stage
		if len(out) == 0 || out[len(out)-1].Stage != k {
			out = append(out, Stage{Stage: k, First: math.NaN(), Mean: math.NaN()})
			sum = 0
		}
		st := &out[len(out)-1]
		c, main := calls[callOf[s.Commit]]
		if main && c.Compactions > forgotten {
			seen.Forget()
			st.Compactions += c.Compactions - forgotten
			forgotten = c.Compactions
		}
		diff, err := exec.Command("git", "--git-dir", snaps.GitDir, "diff", "-U0", "--no-renames", "--no-color", prev, s.Commit).Output()
		if err != nil {
			return nil, err
		}
		hunks, deleted := metrics.ParseDiff(string(diff))
		body := prevBody
		if len(hunks) > 0 || len(deleted) > 0 {
			body = compliance.BodyFiles(func(p string) (string, bool) { return snaps.File(s.Commit, p) })
			if touches(prevBody, body, hunks, deleted) {
				st.Edits++
				if r, n := seen.Count(prevBody); n > 0 {
					share := float64(r) / float64(n)
					if st.Shares == 0 && st.Edits == 1 {
						st.BodyLines, st.ReadLines, st.First = n, r, share
					}
					st.Shares++
					sum += share
					st.Mean = sum / float64(st.Shares)
				}
			}
		}
		for p, h := range hunks {
			seen.Apply(p, h, main && writes[c.Name] && c.Path == p)
		}
		for p := range deleted {
			seen.Delete(p)
		}
		switch {
		case !main || c.Failed:
		case c.Name == "Write":
			seen.All(c.Path)
		case c.Name == "Read":
			seen.Read(c.Path, c.Offset, c.Limit)
		case c.Name == "Grep" && st.Edits == 0:
			st.Greps++
		}
		prev, prevBody = s.Commit, body
	}
	return out, nil
}

// touches reports whether a diff changes a file of the body before or
// after it.
func touches(before, after map[string]bool, hunks map[string][]metrics.Hunk, deleted map[string]bool) bool {
	for p := range hunks {
		if before[p] || after[p] {
			return true
		}
	}
	for p := range deleted {
		if before[p] {
			return true
		}
	}
	return false
}
