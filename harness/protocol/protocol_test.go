package protocol_test

import (
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestNext(t *testing.T) {
	failure := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}
	testCases := map[string]struct {
		k      int
		result protocol.Result
		want   protocol.Step
	}{
		"pass before the last stage sends the next request": {
			k:      3,
			result: protocol.Result{},
			want:   protocol.Step{Message: stage.Request(stage.TypeB, 4), Stage: 4},
		},
		"pass at the last stage completes the trial": {
			k:      stage.Count,
			result: protocol.Result{},
			want:   protocol.Step{Stage: stage.Count, Done: true},
		},
		"failing turn stays at the stage and sends the counterexample back": {
			k:      3,
			result: protocol.Result{Counterexample: &failure},
			want:   protocol.Step{Message: failure.Message(), Stage: 3},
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

func TestScopeOf(t *testing.T) {
	testCases := map[string]struct {
		k    int
		want protocol.Scope
	}{
		"ordinary stage is scored on the per-turn scope":  {k: 18, want: protocol.PerTurn},
		"milestone is scored on the milestone scope":      {k: 19, want: protocol.Milestone},
		"deletion stage is scored on the milestone scope": {k: stage.Deletion, want: protocol.Milestone},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := protocol.ScopeOf(tc.k)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestCounterexample_Message_shouldUseOnlyTheFirstErrorLine(t *testing.T) {
	// setup
	c := protocol.Counterexample{Outcome: protocol.Uncallable, Error: "SyntaxError: Unexpected token\n    at foo.js:1:1"}

	// execute
	got := c.Message()

	// assert
	if strings.Contains(got, "foo.js") || !strings.HasSuffix(got, "エラー: SyntaxError: Unexpected token") {
		t.Errorf("want only the first error line, got %q", got)
	}
}
