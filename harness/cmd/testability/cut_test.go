package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestFollowedByNext_shouldFollowThePlan(t *testing.T) {
	cutTS := stage.PlanOf(stage.CutTypeScript)
	testCases := map[string]struct {
		plan   stage.Plan
		stages []int
		i      int
		want   bool
	}{
		"the next stage passed in the full plan":                  {stage.Full, []int{31, 32, 33}, 1, true},
		"a stage not passed in between":                           {stage.Full, []int{30, 32}, 0, false},
		"the last stage end passed":                               {stage.Full, []int{42, 43}, 1, false},
		"the mode stage follows 32 after TypeScript is cut":       {cutTS, []int{31, 32, stage.Mode}, 1, true},
		"the mode stage follows 41 in the full plan":              {stage.Full, []int{41, stage.Mode}, 0, true},
		"the deletion stage follows the mode stage after the cut": {cutTS, []int{stage.Mode, stage.Deletion}, 0, true},
		"the plan's last stage has no next":                       {cutTS, []int{32, stage.Mode, stage.Deletion}, 2, false},
		"the JSDuck cut ends at the mode stage":                   {stage.PlanOf(stage.CutTypeScriptAndJSDuck), []int{28, stage.Mode}, 1, false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := followedByNext(tc.plan, tc.stages, tc.i)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
