package cost_test

import (
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestCaps_afterACutShouldExtrapolateToThePositionOfTheStage(t *testing.T) {
	// setup: c^_k = k dollars and k seconds
	e := cost.Extrapolation{Slope: 1}
	testCases := map[string]struct {
		plan stage.Plan
		k    int
		want float64
	}{
		"a syntax stage left by the cut":                   {stage.PlanOf(stage.CutTypeScript), 20, 5 * 20},
		"the last syntax stage left, a milestone":          {stage.PlanOf(stage.CutTypeScript), 32, 10 * 32},
		"the mode stage 33rd after the TypeScript cut":     {stage.PlanOf(stage.CutTypeScript), stage.Mode, 3 * 10 * 33},
		"the deletion stage 34th after the TypeScript cut": {stage.PlanOf(stage.CutTypeScript), stage.Deletion, 10 * 34},
		"the mode stage 29th after the JSDuck cut":         {stage.PlanOf(stage.CutTypeScriptAndJSDuck), stage.Mode, 3 * 10 * 29},
		"the mode stage of the full plan":                  {stage.Full, stage.Mode, 3 * 10 * 42},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			c := cost.Caps{Tok: e, Time: e, Plan: tc.plan}

			// execute
			tok, tm := c.TokCap(tc.k), c.TimeCap(tc.k)

			// assert
			if math.Abs(tok-tc.want) > 1e-6 || math.Abs(tm.Seconds()-tc.want) > 1e-6 {
				t.Errorf("want %v, got %v and %v", tc.want, tok, tm)
			}
			if !c.Reached(tc.k, cost.Cost{Tok: tok}) || c.Reached(tc.k, cost.Cost{Tok: tok * 0.999, Time: time.Duration(0.999 * float64(tm))}) {
				t.Error("Reached disagrees with the caps")
			}
		})
	}
}

func TestCaps_shouldPanicAtAStageTheCutRemoved(t *testing.T) {
	// assert
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()

	// execute
	cost.Caps{Tok: cost.Extrapolation{Slope: 1}, Plan: stage.PlanOf(stage.CutTypeScript)}.TokCap(35)
}
