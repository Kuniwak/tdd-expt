// Command dataset writes the cost rows of every accepted pair of a runs
// directory as TSV to stdout, for analysis/model.R and analysis/secondary.R:
// tok and time, the token cost by kind and without cache writes or reads
// (from turns.jsonl), and per stage the send-backs, q_r(k) and its old
// inputs (stage-end.tsv), with the trial's residual defect rate
// (residual.tsv), last stage, completion, interventions and usage-limit
// stops (dataset.Row). Run cmd/stageend first for the rates; without them
// they are NA.
// Usage: dataset <runs dir> > cost.tsv
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: dataset <runs dir>")
		os.Exit(2)
	}
	rows, err := dataset.Load(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := dataset.WriteTSV(os.Stdout, rows); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
