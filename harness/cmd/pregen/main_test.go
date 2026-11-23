package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

func TestStages_shouldDrawEveryStageUpToTheLastWithItsScope(t *testing.T) {
	testCases := map[string]struct {
		last  int
		phase string
		want  []draw
	}{
		"pilot: stage 5 is a temporary milestone": {last: 5, phase: "pilot", want: []draw{
			{1, protocol.PerTurn}, {2, protocol.PerTurn}, {3, protocol.PerTurn}, {4, protocol.PerTurn}, {5, protocol.Milestone}}},
		"main: stage 5 is ordinary": {last: 5, phase: "main", want: []draw{
			{1, protocol.PerTurn}, {2, protocol.PerTurn}, {3, protocol.PerTurn}, {4, protocol.PerTurn}, {5, protocol.PerTurn}}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := stages(tc.last, tc.phase)

			// assert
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
