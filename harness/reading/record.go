package reading

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// Record measures a trial record from its snapshot repository
// (harness/snap.git), turns.jsonl and transcript.jsonl. ok is false when
// the record has no snapshot repository.
func Record(rec string) (stages []Stage, ok bool, err error) {
	gitDir := filepath.Join(rec, "harness", "snap.git")
	if _, err := os.Stat(gitDir); err != nil {
		return nil, false, nil
	}
	turns, err := compliance.ReadTurns(filepath.Join(rec, "turns.jsonl"))
	if err != nil {
		return nil, true, err
	}
	calls, err := ReadCalls(filepath.Join(rec, "transcript.jsonl"))
	if err != nil {
		return nil, true, err
	}
	snaps := compliance.Snapshots{GitDir: gitDir}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		return nil, true, err
	}
	stages, err = Measure(snaps, ordered, turns, calls)
	return stages, true, err
}

// Format writes the stages as the TSV reading.tsv, NA for an undefined
// ratio. Stages are the original stage numbers of the record's plan.
func Format(stages []Stage) string {
	var b strings.Builder
	b.WriteString("stage\tbody_lines\tread_lines\tread_first\tread_mean\tread_edits\tbody_edits\tcompactions\tgreps\n")
	for _, s := range stages {
		fmt.Fprintf(&b, "%d\t%d\t%d\t%s\t%s\t%d\t%d\t%d\t%d\n", s.Stage, s.BodyLines, s.ReadLines, ratio(s.First), ratio(s.Mean), s.Shares, s.Edits, s.Compactions, s.Greps)
	}
	return b.String()
}

func ratio(x float64) string {
	if math.IsNaN(x) {
		return "NA"
	}
	return fmt.Sprintf("%g", x)
}
