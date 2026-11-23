package main

import (
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestStagesUnderCaps_shouldCountTheStagesAfterACut(t *testing.T) {
	// setup: generous caps; the cut removed stages 33 to 41, so stage 42
	// follows stage 32 (independent audit 4, finding 9).
	big := cost.Extrapolation{Intercept: math.Log(1e9)}
	caps := cost.Caps{Tok: big, Time: big, Stage1: cost.Cost{Tok: 1e9, Time: time.Duration(1e18)}}
	perStage := map[int]cost.Cost{}
	for k := 1; k <= 42; k++ {
		perStage[k] = cost.Cost{Tok: 1, Time: time.Second}
	}
	cut := cost.Cut(perStage, cost.CutTypeScript)

	// execute
	got := stagesUnderCaps(caps, cut)

	// assert
	if got != len(cut) {
		t.Errorf("got %d stages, want %d", got, len(cut))
	}
}

func TestUtilizationPerDollar_shouldShrinkWithALargerCurrentWindow(t *testing.T) {
	// setup: a calibration pair of 10 dollars used 20% of the Max window;
	// the Ultra window is twice as large (DR-108 addendum 5).
	got := utilizationPerDollar(0.2, 10, 2)

	// assert
	if math.Abs(got-0.01) > 1e-12 {
		t.Errorf("want 1%% of the window per dollar, got %v", got)
	}
}

func TestWindowScaleDefault_shouldBeTheUltraOverMaxRatio(t *testing.T) {
	if defaultWindowScale != 2 {
		t.Errorf("want 2 (Ultra 10x Pro over Max 5x Pro), got %v", defaultWindowScale)
	}
}
