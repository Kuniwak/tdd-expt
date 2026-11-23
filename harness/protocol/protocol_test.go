package protocol_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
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

func TestResult_Message_shouldKeepTheMessageOfASingleCounterexample(t *testing.T) {
	// setup
	c := protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "a;", Mode: requirement.ModeClosure}

	// execute
	got := protocol.Result{Counterexample: &c}.Message()

	// assert
	want := "お任せします。いまはこの入力が受理されますが、エラーにしてほしいです。\n入力: `a;`（モード: `closure`）"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestResult_Message_shouldListEveryCounterexampleWithItsExpectedAnswer(t *testing.T) {
	// setup
	first := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "typeof a", Mode: requirement.ModeClosure}
	r := protocol.Result{Counterexample: &first, More: []protocol.Counterexample{
		{Outcome: protocol.RejectAccepted, Input: "a...", Mode: requirement.ModeJSDoc},
		{Outcome: protocol.Timeout, Input: "((a))"},
	}}

	// execute
	got := r.Message()

	// assert
	want := "お任せします。いまは次の 3 件の入力の結果が期待と違います。\n" +
		"1. いまはこの入力がエラーになりますが、受理してほしいです。\n   入力: `typeof a`（モード: `closure`）\n" +
		"2. いまはこの入力が受理されますが、エラーにしてほしいです。\n   入力: `a...`（モード: `jsdoc`）\n" +
		"3. いまはこの入力の処理が終わりません。\n   入力: `((a))`"
	if got != want {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
}

func TestSeveral(t *testing.T) {
	a := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a"}
	b := protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "b;"}
	testCases := map[string]struct {
		ces  []protocol.Counterexample
		want []protocol.Counterexample
	}{
		"none is a pass":                   {ces: nil, want: nil},
		"one is the single counterexample": {ces: []protocol.Counterexample{a}, want: []protocol.Counterexample{a}},
		"several keep their order":         {ces: []protocol.Counterexample{b, a}, want: []protocol.Counterexample{b, a}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			r := protocol.Several(tc.ces)

			// assert
			if got := r.Counterexamples(); !slices.Equal(got, tc.want) {
				t.Errorf("want %+v, got %+v", tc.want, got)
			}
			if len(tc.ces) == 1 && r.More != nil {
				t.Errorf("want no further counterexamples for one, got %+v", r.More)
			}
		})
	}
}

func TestCounterexampleLimit_shouldSendTwentyAtTheModeStageAndOneElsewhere(t *testing.T) {
	for k := stage.FirstJSDoc; k <= stage.Count; k++ {
		want := 1
		if k == stage.Mode {
			want = 20
		}
		if got := protocol.CounterexampleLimit(k); got != want {
			t.Errorf("stage %d: want %d, got %d", k, want, got)
		}
	}
}
