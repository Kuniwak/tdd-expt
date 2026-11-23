// Package reading measures how much of the body the agent had read before
// it changed the body (DR-112, assumption G85): the share of the body's
// lines, at the snapshot before a body edit, that the agent saw since its
// last automatic compaction through a Read call or wrote itself through a
// Write or Edit call.
package reading

import "github.com/Kuniwak/tdd-expt/harness/metrics"

// Seen follows, for every file of the working directory, which of its
// current lines the agent has seen.
type Seen struct{ files map[string][]bool }

// NewSeen follows no file yet.
func NewSeen() *Seen { return &Seen{files: map[string][]bool{}} }

// Apply moves the lines of path through one diff of it (hunks in order, as
// git diff -U0 gives them). The lines the hunks add are seen when written
// is true (the agent wrote them), and unseen otherwise.
func (s *Seen) Apply(path string, hunks []metrics.Hunk, written bool) {
	old := s.files[path]
	var out []bool
	i := 0 // the old lines before index i are copied or replaced
	for _, h := range hunks {
		end := h.OldStart - 1 // a change starts at old line OldStart
		if h.OldCount == 0 {
			end = h.OldStart // an insertion follows old line OldStart
		}
		out = append(out, old[i:end]...)
		for range h.NewCount {
			out = append(out, written)
		}
		i = end + h.OldCount
	}
	s.files[path] = append(out, old[i:]...)
}

// Delete forgets a deleted file.
func (s *Seen) Delete(path string) { delete(s.files, path) }

// Read marks n lines of path from line offset (1-based; 0 is the first
// line), as far as the file goes.
func (s *Seen) Read(path string, offset, n int) {
	lines := s.files[path]
	start := max(offset, 1) - 1
	for i := start; i < start+n && i < len(lines); i++ {
		lines[i] = true
	}
}

// All marks every line of path.
func (s *Seen) All(path string) { s.Read(path, 1, len(s.files[path])) }

// Forget marks every line unseen (an automatic compaction).
func (s *Seen) Forget() {
	for _, lines := range s.files {
		clear(lines)
	}
}

// Count returns the seen lines and all lines of the files of body.
func (s *Seen) Count(body map[string]bool) (seen, lines int) {
	for p := range body {
		for _, v := range s.files[p] {
			lines++
			if v {
				seen++
			}
		}
	}
	return seen, lines
}
