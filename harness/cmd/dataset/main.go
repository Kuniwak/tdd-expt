// Command dataset writes the cost rows of every accepted pair of a runs
// directory as TSV to stdout, for analysis/model.R.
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
