package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

func TestStages_shouldDrawEveryStageFromTheFirstToTheLastWithItsScope(t *testing.T) {
	testCases := map[string]struct {
		first, last int
		phase       string
		want        []draw
	}{
		"pilot: stage 5 is a temporary milestone": {first: 1, last: 5, phase: "pilot", want: []draw{
			{1, protocol.PerTurn}, {2, protocol.PerTurn}, {3, protocol.PerTurn}, {4, protocol.PerTurn}, {5, protocol.Milestone}}},
		"main: stage 5 is ordinary": {first: 1, last: 5, phase: "main", want: []draw{
			{1, protocol.PerTurn}, {2, protocol.PerTurn}, {3, protocol.PerTurn}, {4, protocol.PerTurn}, {5, protocol.PerTurn}}},
		"stage 42 alone, a milestone (the stage-42 measurement)": {first: 42, last: 42, phase: "main", want: []draw{
			{42, protocol.Milestone}}},
		"from stage 4": {first: 4, last: 6, phase: "pilot", want: []draw{
			{4, protocol.PerTurn}, {5, protocol.Milestone}, {6, protocol.PerTurn}}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := stages(tc.first, tc.last, tc.phase)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("want %v, got %v", tc.want, got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("want %v, got %v", tc.want, got)
				}
			}
		})
	}
}

func TestStages_shouldRefuseStagesOutsideOneToFortyThree(t *testing.T) {
	testCases := map[string]struct{ first, last int }{
		"first below 1":        {first: 0, last: 5},
		"last before first":    {first: 6, last: 5},
		"last after stage 43":  {first: 42, last: 44},
		"first after stage 43": {first: 44, last: 44},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			_, err := stages(tc.first, tc.last, "main")

			// assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestStages_shouldAcceptTheBoundaries(t *testing.T) {
	// execute
	got, err := stages(1, 43, "main")

	// assert
	if err != nil || len(got) != 43 || got[0].stage != 1 || got[42].stage != 43 {
		t.Errorf("want stages 1..43, got %v (%v)", got, err)
	}
}
