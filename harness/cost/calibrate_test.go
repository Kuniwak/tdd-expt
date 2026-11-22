package cost_test

import (
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// caps with c^_k = 1 dollar and 1 second at every stage: B_k = 5 (10 at a milestone).
var flat = cost.Caps{Tok: cost.Extrapolation{}, Time: cost.Extrapolation{}}

func trialAt(k int, tok float64) map[int]cost.Cost {
	return map[int]cost.Cost{k: {Tok: tok, Time: time.Millisecond}}
}

func TestCaps_ReachedShouldScaleTheMultipliers(t *testing.T) {
	// setup
	scaled := flat
	scaled.Scale = 2

	// assert: stage 4 is ordinary (B = 5, scaled 10); stage 19 is a milestone (B = 10, scaled 20)
	if !flat.Reached(4, cost.Cost{Tok: 5}) || scaled.Reached(4, cost.Cost{Tok: 9.9}) || !scaled.Reached(4, cost.Cost{Tok: 10}) {
		t.Errorf("ordinary stage: scale 2 should move the cap from 5 to 10")
	}
	if scaled.Reached(19, cost.Cost{Tok: 19.9}) || !scaled.Reached(19, cost.Cost{Tok: 20}) {
		t.Errorf("milestone: scale 2 should move the cap from 10 to 20")
	}
}

func TestTruncationRate(t *testing.T) {
	// setup: two of four trials exceed 5 at stage 4
	trials := []map[int]cost.Cost{trialAt(4, 6), trialAt(4, 1), trialAt(4, 7), trialAt(4, 2)}

	// execute
	got := cost.TruncationRate(flat, trials)

	// assert
	if got != 0.5 {
		t.Errorf("want 0.5, got %v", got)
	}
}

func TestCalibrate_shouldDoubleTheScaleUntilAtMostOneFifthIsTruncated(t *testing.T) {
	testCases := map[string]struct {
		costs []float64
		want  float64
	}{
		"no truncation":            {costs: []float64{1, 1, 1, 1, 1}, want: 1},
		"one in five is allowed":   {costs: []float64{6, 1, 1, 1, 1}, want: 1},
		"two in five need scale 2": {costs: []float64{6, 9, 1, 1, 1}, want: 2},
		"needs scale 4":            {costs: []float64{11, 19, 1, 1, 1}, want: 4},
		"stops at scale 8":         {costs: []float64{100, 100, 100, 1, 1}, want: 8},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			var trials []map[int]cost.Cost
			for _, c := range tc.costs {
				trials = append(trials, trialAt(4, c))
			}

			// execute
			got := cost.Calibrate(flat, trials)

			// assert
			if got.Scale != tc.want {
				t.Errorf("want scale %v, got %v", tc.want, got.Scale)
			}
		})
	}
}
