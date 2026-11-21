package protocol_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestNext(t *testing.T) {
	testCases := map[string]struct {
		k      int
		result protocol.Result
		want   protocol.Step
	}{
		"pass before the last stage sends the next request": {
			k:      3,
			result: protocol.Result{Passed: true},
			want:   protocol.Step{Message: stage.Request(stage.TypeB, 4), Stage: 4},
		},
		"pass at the last stage completes the trial": {
			k:      stage.Count,
			result: protocol.Result{Passed: true},
			want:   protocol.Step{Stage: stage.Count, Done: true},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := protocol.Next(stage.TypeB, tc.k, tc.result)

			// assert
			if got != tc.want {
				t.Errorf("want %+v, got %+v", tc.want, got)
			}
		})
	}
}
