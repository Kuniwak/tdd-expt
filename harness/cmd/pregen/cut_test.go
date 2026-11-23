package main

import (
	"reflect"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestStagesIn_shouldDrawOnlyTheStagesOfThePlan(t *testing.T) {
	testCases := map[string]struct {
		plan        stage.Plan
		first, last int
		want        []draw
	}{
		"the TypeScript cut from 31": {stage.PlanOf(stage.CutTypeScript), 31, 43, []draw{
			{31, protocol.PerTurn}, {32, protocol.Milestone}, {stage.Mode, protocol.Milestone}, {stage.Deletion, protocol.Milestone}}},
		"the JSDuck cut from 27": {stage.PlanOf(stage.CutTypeScriptAndJSDuck), 27, 43, []draw{
			{27, protocol.PerTurn}, {28, protocol.Milestone}, {stage.Mode, protocol.Milestone}}},
		"the full plan": {stage.Full, 40, 43, []draw{
			{40, protocol.PerTurn}, {41, protocol.Milestone}, {stage.Mode, protocol.Milestone}, {stage.Deletion, protocol.Milestone}}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := stagesIn(tc.plan, tc.first, tc.last, "main")

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
