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

func TestCaps_shouldTripleTheCapAtTheStageOfTheModes(t *testing.T) {
	// setup: stages 41, 42 and 43 are milestones: B = 10 by the ordinary
	// rule, scaled 2 to 20; stage 42 has three times that (DR-105).
	scaled := flat
	scaled.Scale = 2
	testCases := map[string]struct {
		k        int
		wantTok  float64
		wantTime time.Duration
	}{
		"stage 41": {k: 41, wantTok: 20, wantTime: 20 * time.Second},
		"stage 42": {k: 42, wantTok: 60, wantTime: 60 * time.Second},
		"stage 43": {k: 43, wantTok: 20, wantTime: 20 * time.Second},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			tok, tim := scaled.TokCap(tc.k), scaled.TimeCap(tc.k)

			// assert
			if tok != tc.wantTok || tim != tc.wantTime {
				t.Errorf("want %v and %v, got %v and %v", tc.wantTok, tc.wantTime, tok, tim)
			}
			if scaled.Reached(tc.k, cost.Cost{Tok: tc.wantTok - 0.1, Time: tc.wantTime - time.Millisecond}) ||
				!scaled.Reached(tc.k, cost.Cost{Tok: tc.wantTok}) || !scaled.Reached(tc.k, cost.Cost{Time: tc.wantTime}) {
				t.Errorf("want the trial truncated at %v or %v", tc.wantTok, tc.wantTime)
			}
		})
	}
}

func TestCalibrate_shouldPredictTruncationsWithTheCapsOfTheOrdinaryRule(t *testing.T) {
	// setup: two of five calibration trials spent 15 at stage 42, above
	// the ordinary cap of a milestone (10) and below three times it (30).
	trials := []map[int]cost.Cost{trialAt(42, 15), trialAt(42, 15), trialAt(42, 1), trialAt(42, 1), trialAt(42, 1)}

	// execute
	rate := cost.TruncationRate(flat, trials)
	got := cost.Calibrate(flat, trials)

	// assert: the calibration counts them truncated and doubles the scale
	// as the ordinary rule does; the tripled cap applies afterwards.
	if rate != 0.4 || got.Scale != 2 {
		t.Errorf("want a rate of 0.4 and scale 2, got %v and %v", rate, got.Scale)
	}
}

func TestTruncationRate_shouldCountACostAtTheOrdinaryCapAsTruncated(t *testing.T) {
	// setup: at stage 42 the ordinary cap of a milestone is 10 dollars and
	// 10 seconds; one trial reaches it in dollars, one in seconds, one in
	// neither.
	trials := []map[int]cost.Cost{
		{42: {Tok: 10, Time: time.Second}},
		{42: {Tok: 1, Time: 10 * time.Second}},
		{42: {Tok: 9.9, Time: 9 * time.Second}},
		{42: {Tok: 1, Time: time.Second}},
	}

	// execute
	got := cost.TruncationRate(flat, trials)

	// assert: reaching the cap truncates, as in Caps.Reached.
	if got != 0.5 {
		t.Errorf("want 0.5, got %v", got)
	}
}
