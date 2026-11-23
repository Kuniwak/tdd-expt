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

func TestCaps_WaitBudgetShouldSumTheTimeCapsOfThePlansStages(t *testing.T) {
	// setup: c^time = a minute at every stage, 2 minutes at stage 1; the
	// cap is 5 times that, 10 times at a milestone, and 3 times more at the
	// stage of the modes
	for _, plan := range []stage.Plan{stage.Full, stage.PlanOf(stage.CutTypeScript), stage.PlanOf(stage.CutTypeScriptAndJSDuck)} {
		c := cost.Caps{Tok: cost.Extrapolation{}, Time: cost.Extrapolation{Intercept: math.Log(60)},
			Stage1: cost.Cost{Tok: 1, Time: 2 * time.Minute}, Plan: plan}
		var want time.Duration
		for _, k := range plan.Stages() {
			switch {
			case k == 1:
				want += 10 * time.Minute
			case k == stage.Mode:
				want += 30 * time.Minute
			case stage.IsMilestone(k):
				want += 10 * time.Minute
			default:
				want += 5 * time.Minute
			}
		}

		// execute
		got := c.WaitBudget()

		// assert: Σ_k B^time_k over the stages the trial runs (DR-115)
		if d := got - want; d < -time.Second || d > time.Second {
			t.Errorf("%v: want %v, got %v", plan.Cut(), want, got)
		}
	}
}
