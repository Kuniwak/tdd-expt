package stats_test

import (
	"math"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stats"
)

func TestLeastSquares(t *testing.T) {
	testCases := map[string]struct {
		xs, ys    []float64
		intercept float64
		slope     float64
	}{
		"points on a line":  {xs: []float64{0, 1, 2}, ys: []float64{1, 3, 5}, intercept: 1, slope: 2},
		"points off a line": {xs: []float64{0, 1, 2, 3}, ys: []float64{0, 2, 1, 3}, intercept: 0.3, slope: 0.8},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			intercept, slope := stats.LeastSquares(tc.xs, tc.ys)

			// assert
			if math.Abs(intercept-tc.intercept) > 1e-12 || math.Abs(slope-tc.slope) > 1e-12 {
				t.Errorf("want (%v, %v), got (%v, %v)", tc.intercept, tc.slope, intercept, slope)
			}
		})
	}
}
