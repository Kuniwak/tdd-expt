package scorer_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// impl returns a fake parse deciding each input with decide.
func impl(decide func(string) scorer.Outcome) scorer.Call {
	return func(input string, _ requirement.Mode) (scorer.Result, error) {
		return scorer.Result{Outcome: decide(input)}, nil
	}
}

// rejectsSemicolons is a fake judge whose four oracles reject exactly the
// inputs containing ";".
func rejectsSemicolons(s string) (requirement.Verdicts, error) {
	ok := !strings.Contains(s, ";")
	return requirement.Verdicts{stage.JSDoc: ok, stage.Closure: ok, stage.JSDuck: ok, stage.TypeScript: ok}, nil
}

// unionCases returns valid stage-3 cases using the union, and one mutation.
func unionCases() []sample.Case {
	rng := rand.New(rand.NewPCG(4, 4))
	var cases []sample.Case
	for i := 0; i < 10; i++ {
		t := generator.GenerateContaining(rng, 3, generator.AppendixC, 3)
		cases = append(cases, sample.Case{Input: t.Print(generator.Compact), Want: requirement.Accept, Tree: t, Style: generator.Compact})
	}
	return append(cases, sample.Case{Input: "abc;d|e", Want: requirement.Reject})
}

func TestScore(t *testing.T) {
	testCases := map[string]struct {
		decide func(string) scorer.Outcome
		want   *protocol.Counterexample
	}{
		"correct implementation passes": {
			decide: func(s string) scorer.Outcome {
				if strings.Contains(s, ";") {
					return scorer.Rejected
				}
				return scorer.Accepted
			},
			want: nil,
		},
		"rejecting unions gives the smallest union": {
			decide: func(s string) scorer.Outcome {
				if strings.Contains(s, "|") || strings.Contains(s, ";") {
					return scorer.Rejected
				}
				return scorer.Accepted
			},
			want: &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|a"},
		},
		"accepting everything gives the smallest invalid input": {
			decide: func(string) scorer.Outcome { return scorer.Accepted },
			want:   &protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: ";"},
		},
		"uncallable stops at once": {
			decide: func(string) scorer.Outcome { return scorer.Uncallable },
			want:   &protocol.Counterexample{Outcome: protocol.Uncallable},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, _, err := scorer.Score(unionCases(), 3, protocol.PerTurn, impl(tc.decide), rejectsSemicolons)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if (got.Counterexample == nil) != (tc.want == nil) || got.Counterexample != nil && *got.Counterexample != *tc.want {
				t.Errorf("want %+v, got %+v", tc.want, got.Counterexample)
			}
		})
	}
}

func TestScore_shouldStopAtTheFirstTimeout(t *testing.T) {
	// setup
	cases := unionCases()
	slow := cases[2].Input
	decide := func(s string) scorer.Outcome {
		if s == slow {
			return scorer.TimedOut
		}
		return scorer.Accepted
	}

	// execute
	got, records, err := scorer.Score(cases, 3, protocol.PerTurn, impl(decide), rejectsSemicolons)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := protocol.Counterexample{Outcome: protocol.Timeout, Input: slow}
	if got.Counterexample == nil || *got.Counterexample != want || len(records) != 3 {
		t.Errorf("want %+v after 3 calls, got %+v after %d", want, got.Counterexample, len(records))
	}
}
