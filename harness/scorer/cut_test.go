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

func TestScoreIn_shrinkingShouldKeepTheRequirementOfThePlan(t *testing.T) {
	// setup: TypeScript's oracle accepts every input; the others only
	// unions. At the mode stage of the full plan a lone name is to be
	// accepted (TypeScript is active); after TypeScript is cut it has no
	// requirement, so shrinking a union must stop at a union.
	judge := func(s string) (requirement.Verdicts, error) {
		u := strings.Contains(s, "|")
		return requirement.Verdicts{stage.JSDoc: u, stage.Closure: u, stage.JSDuck: u, stage.TypeScript: true}, nil
	}
	rng := rand.New(rand.NewPCG(4, 4))
	tree := generator.GenerateContaining(rng, 3, generator.AppendixC, 3)
	cases := []sample.Case{{Input: tree.Print(generator.Compact), Want: requirement.Accept, Tree: tree, Style: generator.Compact}}
	rejectsAll := impl(func(string) scorer.Outcome { return scorer.Rejected })
	testCases := map[string]struct {
		plan  stage.Plan
		union bool
	}{
		"full plan":      {stage.Full, false},
		"TypeScript cut": {stage.PlanOf(stage.CutTypeScript), true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, _, err := scorer.ScoreIn(tc.plan, cases, stage.Mode, protocol.Milestone, 1, rand.New(rand.NewPCG(1, 1)), rejectsAll, judge)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Counterexample == nil || got.Counterexample.Outcome != protocol.AcceptRejected {
				t.Fatalf("want an accept-rejected counterexample, got %+v", got)
			}
			if strings.Contains(got.Counterexample.Input, "|") != tc.union {
				t.Errorf("counterexample %q: want a union %v", got.Counterexample.Input, tc.union)
			}
		})
	}
}
