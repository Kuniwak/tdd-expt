// Command dataset writes the cost rows of every accepted pair of a runs
// directory as TSV to stdout, for analysis/model.R and analysis/secondary.R:
// tok and time, the token cost by kind and without cache writes or reads
// (from turns.jsonl), and per stage the send-backs, q_r(k) and its old
// inputs (stage-end.tsv), with the trial's residual defect rate
// (residual.tsv), last stage, completion, interventions and usage-limit
// stops (dataset.Row). Run cmd/stageend first for the rates; without them
// they are NA. The stages are numbered in the order each record's plan
// (stage-plan.txt) runs them, 1..n after a cut (formal-plan.md 3.4, G75).
// With -resends it writes instead, over every attempt, the number of turns
// that ended with an error and were sent again, and of the records
// truncated while sending one again, per kind of error and group (DR-093,
// DR-114, assumption G76); -pooled sums the groups for the pilot.
// Usage: dataset <runs dir> > cost.tsv
//
//	dataset -resends [-pooled] <runs dir> > resends.tsv
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func main() {
	resends := flag.Bool("resends", false, "instead, count the turns that ended with an error and were sent again, and the records truncated while sending one again, per kind of error and group (DR-114), over every attempt")
	pooled := flag.Bool("pooled", false, "with -resends, sum the groups (the pilot)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: dataset [-resends [-pooled]] <runs dir>")
		os.Exit(2)
	}
	if err := run(os.Stdout, flag.Arg(0), *resends, *pooled); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func run(w io.Writer, runs string, resends, pooled bool) error {
	if resends {
		counts, err := dataset.Resends(runs, pooled)
		if err != nil {
			return err
		}
		return dataset.WriteResends(w, counts)
	}
	rows, err := dataset.Load(runs)
	if err != nil {
		return err
	}
	return dataset.WriteTSV(w, rows)
}
