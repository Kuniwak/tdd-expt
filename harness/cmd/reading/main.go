// Command reading measures how much of the body the agent had read before
// it changed the body (DR-112, assumption G85): for every accepted pair of a
// runs directory it writes reading.tsv (reading.Format, a row per stage
// with a snapshot) into each trial record, from the record's snapshots,
// turns.jsonl and transcript.jsonl. It needs no container.
//
// Usage: reading <runs dir>
// The records are found without their groups (layout.Records), and an
// error names a record by its pair and attempt only (blinding, G42).
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/reading"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: reading <runs dir>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// run measures every accepted pair and stops at the first error. The
// records without snapshots are counted by pair, so that the note does
// not tell which trial lacks them.
func run(runs string, log io.Writer) error {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return err
	}
	accepted, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		return err
	}
	for _, a := range accepted {
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return err
		}
		missing := 0
		for _, rec := range recs {
			stages, ok, err := reading.Record(rec)
			if err == nil && ok {
				err = os.WriteFile(filepath.Join(rec, "reading.tsv"), []byte(reading.Format(stages)), 0o644)
			}
			if err != nil {
				return blind.Error(rec, err)
			}
			if !ok {
				missing++
			}
		}
		if missing > 0 {
			fmt.Fprintf(log, "pair %s %s: %d of %d records have no snapshot repository\n", a.Pair, a.Attempt, missing, len(recs))
		}
		fmt.Fprintf(log, "pair %s %s measured\n", a.Pair, a.Attempt)
	}
	return nil
}
