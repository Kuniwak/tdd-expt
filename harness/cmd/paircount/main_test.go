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
