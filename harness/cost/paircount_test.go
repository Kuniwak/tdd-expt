package cost_test

import (
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestCappedTrialCost_shouldStopAtTheFirstStageReachingItsCap(t *testing.T) {
	// setup: caps of 5 dollars at every stage (flat fit at 1, scale 1)
	caps := cost.Caps{Tok: cost.Extrapolation{Intercept: 0}, Time: cost.Extrapolation{Intercept: math.Log(1e6)}, Stage1: cost.Cost{Tok: 1, Time: time.Hour}}
	trial := map[int]cost.Cost{1: {Tok: 1}, 2: {Tok: 2}, 3: {Tok: 9}, 4: {Tok: 3}}

	// execute: stage 3 reaches its cap, so the trial would stop there
	got := cost.CappedTrialCost(caps, trial)

	// assert: 1 + 2 + 5
	if math.Abs(got-8) > 1e-9 {
		t.Errorf("want 8, got %v", got)
	}
}

func TestPairCount_shouldTakeTheSmallerOfTheWallClockAndTheSevenDayBounds(t *testing.T) {
	// setup: 21 days; a pair takes 6 hours; 0.3 of the seven-day window per pair
	in := cost.PairCountInput{Days: 21, PairHours: 6, PairUtilization: 0.3}

	// execute
	got := cost.PairCount(in)

	// assert: wall clock floor(21*24/6) = 84, window floor(3 / 0.3) = 10
	if got.WallClock != 84 || got.Window != 10 || got.Pairs != 10 {
		t.Errorf("want 84, 10, 10, got %+v", got)
	}
}

// DR-108: the seven-day window can be reset once in the study, which adds
// one window to the D / 7 weeks.
func TestPairCount_shouldAddTheResetsOfTheSevenDayWindow(t *testing.T) {
	// setup: as above, with one reset
	in := cost.PairCountInput{Days: 21, PairHours: 6, PairUtilization: 0.3, ExtraWindows: 1}

	// execute
	got := cost.PairCount(in)

	// assert: window floor((3 + 1) / 0.3) = 13
	if got.Window != 13 || got.Pairs != 13 {
		t.Errorf("want 13 and 13, got %+v", got)
	}
}

func TestCut_shouldDropTheSchoolsOfPlan34(t *testing.T) {
	// setup
	all := map[int]cost.Cost{}
	for k := 1; k <= 43; k++ {
		all[k] = cost.Cost{Tok: 1}
	}

	// execute
	ts := cost.Cut(all, cost.CutTypeScript)
	both := cost.Cut(all, cost.CutTypeScriptAndJSDuck)

	// assert: TypeScript is 33..41; JSDuck adds 29..32 and the deletion 43
	_, has42 := ts[42]
	_, has43 := both[43]
	if len(ts) != 34 || !has42 || len(both) != 29 || has43 {
		t.Errorf("want 34 stages with 42, and 29 without 43; got %d (42: %v) and %d (43: %v)", len(ts), has42, len(both), has43)
	}
}
