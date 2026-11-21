package protocol_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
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
		"rejecting an input that must be accepted sends it back": {
			k: 3,
			result: protocol.Result{Counterexample: protocol.Counterexample{
				Outcome: protocol.AcceptRejected,
				Input:   "a|b",
			}},
			want: protocol.Step{
				Message: "お任せします。いまはこの入力がエラーになりますが、受理してほしいです。\n入力: `a|b`",
				Stage:   3,
			},
		},
		"accepting an input that must be rejected sends it back": {
			k: 3,
			result: protocol.Result{Counterexample: protocol.Counterexample{
				Outcome: protocol.RejectAccepted,
				Input:   "a||b",
			}},
			want: protocol.Step{
				Message: "お任せします。いまはこの入力が受理されますが、エラーにしてほしいです。\n入力: `a||b`",
				Stage:   3,
			},
		},
		"timing out on an input sends it back": {
			k: 3,
			result: protocol.Result{Counterexample: protocol.Counterexample{
				Outcome: protocol.Timeout,
				Input:   "(((a",
			}},
			want: protocol.Step{
				Message: "お任せします。いまはこの入力の処理が終わりません。\n入力: `(((a`",
				Stage:   3,
			},
		},
		"a counterexample in a mode names the mode": {
			k: stage.Mode,
			result: protocol.Result{Counterexample: protocol.Counterexample{
				Outcome: protocol.RejectAccepted,
				Input:   "a<b>",
				Mode:    requirement.ModeClosure,
			}},
			want: protocol.Step{
				Message: "お任せします。いまはこの入力が受理されますが、エラーにしてほしいです。\n入力: `a<b>`（モード: `closure`）",
				Stage:   stage.Mode,
			},
		},
		"an uncallable parse reports the first line of the error": {
			k: 1,
			result: protocol.Result{Counterexample: protocol.Counterexample{
				Outcome: protocol.Uncallable,
				Error:   "SyntaxError: Unexpected token\n    at foo.js:1:1",
			}},
			want: protocol.Step{
				Message: "お任せします。いまは `src/index.ts` の `parse(input)` が呼べません。\nエラー: SyntaxError: Unexpected token",
				Stage:   1,
			},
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
