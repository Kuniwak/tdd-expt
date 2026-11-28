package main

import (
	"sort"

	"github.com/Kuniwak/tdd-expt/harness/testability"
)

// summary is what one stage's row reports of its per-test coverage: the
// number of tests run on their own and the medians over them of the shares
// of the body's branches and statements each covered (G156). A median is nil
// without tests.
type summary struct {
	Tests                int      `json:"tests"`
	BranchShareMedian    *float64 `json:"branch_share_median"`
	StatementShareMedian *float64 `json:"statement_share_median"`
}

func summarize(tests []testability.TestCoverage) summary {
	var b, s []float64
	for _, c := range tests {
		if c.BranchesTotal > 0 {
			b = append(b, float64(c.BranchesCovered)/float64(c.BranchesTotal))
		}
		if c.StatementsTotal > 0 {
			s = append(s, float64(c.StatementsCovered)/float64(c.StatementsTotal))
		}
	}
	return summary{Tests: len(tests), BranchShareMedian: median(b), StatementShareMedian: median(s)}
}

func median(x []float64) *float64 {
	if len(x) == 0 {
		return nil
	}
	sort.Float64s(x)
	m := x[len(x)/2]
	if len(x)%2 == 0 {
		m = (x[len(x)/2-1] + x[len(x)/2]) / 2
	}
	return &m
}
