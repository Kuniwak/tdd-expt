// Command dataset writes the cost rows of every accepted pair of a runs
// directory as TSV to stdout, for analysis/model.R and analysis/secondary.R:
// tok and time, the token cost by kind and without cache writes or reads
// (from turns.jsonl), and per stage the send-backs, q_r(k) and its old
// inputs (stage-end.tsv), with the trial's residual defect rate
// (residual.tsv), last stage, completion, interventions and usage-limit
// stops (dataset.Row). Run cmd/stageend first for the rates; without them
// they are NA. The stages are numbered in the order each record's plan
// (stage-plan.txt) runs them, 1..n after a cut (formal-plan.md 3.4, G75).
// With -unrecovered it writes instead, over every attempt, the number of
// records stopped by a turn that resending did not recover, per kind of
// error and group (DR-093); -pooled sums the groups for the pilot.
// Usage: dataset <runs dir> > cost.tsv
//
//	dataset -unrecovered [-pooled] <runs dir> > unrecovered.tsv
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func main() {
	unrecovered := flag.Bool("unrecovered", false, "instead, count the records stopped by a turn that resending did not recover, per kind of error and group (DR-093), over every attempt")
	pooled := flag.Bool("pooled", false, "with -unrecovered, sum the groups (the pilot)")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: dataset [-unrecovered [-pooled]] <runs dir>")
		os.Exit(2)
	}
	if err := run(os.Stdout, flag.Arg(0), *unrecovered, *pooled); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func run(w io.Writer, runs string, unrecovered, pooled bool) error {
	if unrecovered {
		counts, err := dataset.Unrecovered(runs, pooled)
		if err != nil {
			return err
		}
		return dataset.WriteUnrecovered(w, counts)
	}
	rows, err := dataset.Load(runs)
	if err != nil {
		return err
	}
	return dataset.WriteTSV(w, rows)
}
