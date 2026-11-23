package protocol_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestNextIn_shouldFollowThePlan(t *testing.T) {
	cutTS := stage.PlanOf(stage.CutTypeScript)
	cutJSDuck := stage.PlanOf(stage.CutTypeScriptAndJSDuck)
	failed := protocol.Result{Counterexample: &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a"}}
	testCases := map[string]struct {
		plan   stage.Plan
		k      int
		result protocol.Result
		want   protocol.Step
	}{
		"the full plan goes from 32 to 33": {stage.Full, 32, protocol.Result{}, protocol.Step{Stage: 33, Message: stage.Request(stage.TypeB, 33)}},
		"the TypeScript cut goes from 32 to the mode stage with its request": {cutTS, 32, protocol.Result{},
			protocol.Step{Stage: stage.Mode, Message: cutTS.Request(stage.TypeB, stage.Mode)}},
		"the TypeScript cut goes from the mode stage to the deletion stage": {cutTS, stage.Mode, protocol.Result{},
			protocol.Step{Stage: stage.Deletion, Message: stage.Request(stage.TypeB, stage.Deletion)}},
		"the TypeScript cut ends after the deletion stage": {cutTS, stage.Deletion, protocol.Result{}, protocol.Step{Stage: stage.Deletion, Done: true}},
		"the JSDuck cut goes from 28 to the mode stage": {cutJSDuck, 28, protocol.Result{},
			protocol.Step{Stage: stage.Mode, Message: cutJSDuck.Request(stage.TypeB, stage.Mode)}},
		"the JSDuck cut ends after the mode stage":        {cutJSDuck, stage.Mode, protocol.Result{}, protocol.Step{Stage: stage.Mode, Done: true}},
		"a counterexample stays at the stage after a cut": {cutJSDuck, stage.Mode, failed, protocol.Step{Stage: stage.Mode, Message: failed.Message()}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := protocol.NextIn(tc.plan, stage.TypeB, tc.k, tc.result)

			// assert
			if got != tc.want {
				t.Errorf("want %+v, got %+v", tc.want, got)
			}
		})
	}
}
