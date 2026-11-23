package scorer_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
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
			got, _, err := scorer.Score(unionCases(), 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(1, 1)), impl(tc.decide), rejectsSemicolons)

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
	got, records, err := scorer.Score(cases, 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(1, 1)), impl(decide), rejectsSemicolons)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := protocol.Counterexample{Outcome: protocol.Timeout, Input: slow}
	if got.Counterexample == nil || *got.Counterexample != want || len(records) != 3 {
		t.Errorf("want %+v after 3 calls, got %+v after %d", want, got.Counterexample, len(records))
	}
}

// lockedWrongCases returns a sample with three wrong mutations of different
// lengths around valid inputs, a judge rejecting only those mutations (so
// shrinking keeps the chosen one), and an implementation accepting everything.
func lockedWrongCases() ([]sample.Case, []string, scorer.Judge, scorer.Call) {
	wrong := []string{"a;;;", "zz;", "m;"}
	cases := []sample.Case{
		{Input: "abc", Want: requirement.Accept},
		{Input: wrong[0], Want: requirement.Reject},
		{Input: "a|b", Want: requirement.Accept},
		{Input: wrong[1], Want: requirement.Reject},
		{Input: wrong[2], Want: requirement.Reject},
		{Input: "x", Want: requirement.Accept},
	}
	judge := func(s string) (requirement.Verdicts, error) {
		ok := !slices.Contains(wrong, s)
		return requirement.Verdicts{stage.JSDoc: ok, stage.Closure: ok, stage.JSDuck: ok, stage.TypeScript: ok}, nil
	}
	return cases, wrong, judge, impl(func(string) scorer.Outcome { return scorer.Accepted })
}

func TestScore_shouldChooseTheSameWrongInputForTheSameSeed(t *testing.T) {
	cases, _, judge, acceptAll := lockedWrongCases()
	for seed := uint64(0); seed < 20; seed++ {
		// execute
		a, _, err := scorer.Score(cases, 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)
		b, _, err2 := scorer.Score(cases, 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)

		// assert
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		if a.Counterexample == nil || b.Counterexample == nil || *a.Counterexample != *b.Counterexample {
			t.Errorf("seed %d: got %+v and %+v", seed, a.Counterexample, b.Counterexample)
		}
	}
}

func TestScore_shouldChooseAnyWrongInputAtRandom(t *testing.T) {
	// setup
	cases, wrong, judge, acceptAll := lockedWrongCases()
	chosen := map[string]int{}

	// execute
	for seed := uint64(0); seed < 60; seed++ {
		got, _, err := scorer.Score(cases, 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)
		if err != nil {
			t.Fatal(err)
		}
		if got.Counterexample == nil || got.Counterexample.Outcome != protocol.RejectAccepted {
			t.Fatalf("seed %d: want a wrongly accepted input, got %+v", seed, got.Counterexample)
		}
		chosen[got.Counterexample.Input]++
	}

	// assert: every wrong input, and nothing else, is chosen for some seed.
	for _, w := range wrong {
		if chosen[w] == 0 {
			t.Errorf("%q was never chosen: %v", w, chosen)
		}
	}
	if len(chosen) != len(wrong) {
		t.Errorf("want only the wrong inputs %v, got %v", wrong, chosen)
	}
}

func TestScore_perTurnShrinkingShouldKeepTheStagesElement(t *testing.T) {
	for _, k := range []int{3, stage.LastSyntax} {
		t.Run(fmt.Sprintf("stage %d", k), func(t *testing.T) {
			// setup: an implementation rejecting everything, so shrinking
			// alone decides which element the counterexample keeps.
			tree := generator.GenerateContaining(rand.New(rand.NewPCG(5, 5)), k, generator.AppendixC, requirement.Element(k))
			cases := []sample.Case{{Input: tree.Print(generator.Compact), Want: requirement.Accept, Tree: tree, Style: generator.Compact}}
			rejectAll := impl(func(string) scorer.Outcome { return scorer.Rejected })

			// execute
			got, _, err := scorer.Score(cases, k, protocol.PerTurn, 1, rand.New(rand.NewPCG(1, 1)), rejectAll, rejectsSemicolons)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Counterexample == nil {
				t.Fatal("want a counterexample, got none")
			}
			use, ok := generator.Recognize(got.Counterexample.Input)
			if !ok || !slices.Contains(use, requirement.Element(k)) {
				t.Errorf("counterexample %q lacks element %d (use %v)", got.Counterexample.Input, k, use)
			}
		})
	}
}

func TestScore_shouldReturnEveryWrongInputUpToTheLimit(t *testing.T) {
	cases, wrong, judge, acceptAll := lockedWrongCases()
	for _, limit := range []int{2, 3, 20} {
		t.Run(fmt.Sprintf("limit %d", limit), func(t *testing.T) {
			for seed := uint64(0); seed < 20; seed++ {
				// execute
				got, _, err := scorer.Score(cases, 3, protocol.PerTurn, limit, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)

				// assert: min(limit, 3) different wrong inputs.
				if err != nil {
					t.Fatal(err)
				}
				ces := got.Counterexamples()
				seen := map[string]bool{}
				for _, c := range ces {
					if c.Outcome != protocol.RejectAccepted || !slices.Contains(wrong, c.Input) || seen[c.Input] {
						t.Errorf("seed %d: want different wrong inputs, got %+v", seed, ces)
					}
					seen[c.Input] = true
				}
				if want := min(limit, len(wrong)); len(ces) != want {
					t.Errorf("seed %d: want %d counterexamples, got %+v", seed, want, ces)
				}
			}
		})
	}
}

func TestScore_shouldChooseTheFirstCounterexampleAsWithOne(t *testing.T) {
	// setup: the counterexamples are drawn one after another without
	// replacement, so the first is the one a limit of 1 chooses (G55).
	cases, _, judge, acceptAll := lockedWrongCases()
	for seed := uint64(0); seed < 20; seed++ {
		// execute
		one, _, err := scorer.Score(cases, 3, protocol.PerTurn, 1, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)
		many, _, err2 := scorer.Score(cases, 3, protocol.PerTurn, 20, rand.New(rand.NewPCG(seed, seed)), acceptAll, judge)

		// assert
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		if *one.Counterexample != *many.Counterexample {
			t.Errorf("seed %d: want %+v first, got %+v", seed, one.Counterexample, many.Counterexample)
		}
	}
}

func TestScore_shouldSendACounterexampleShrunkFromSeveralInputsOnce(t *testing.T) {
	// setup: every union shrinks to the smallest union.
	rejectUnions := impl(func(s string) scorer.Outcome {
		if strings.Contains(s, "|") || strings.Contains(s, ";") {
			return scorer.Rejected
		}
		return scorer.Accepted
	})

	// execute
	got, _, err := scorer.Score(unionCases(), 3, protocol.PerTurn, 20, rand.New(rand.NewPCG(1, 1)), rejectUnions, rejectsSemicolons)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []protocol.Counterexample{{Outcome: protocol.AcceptRejected, Input: "a|a"}}
	if ces := got.Counterexamples(); !slices.Equal(ces, want) {
		t.Errorf("want %+v, got %+v", want, ces)
	}
}

func TestScore_shouldStopAtTheFirstTimeoutWhateverTheLimit(t *testing.T) {
	// setup: a wrong input before the slow one.
	cases := append([]sample.Case{{Input: "q;", Want: requirement.Reject}}, unionCases()...)
	slow := cases[3].Input
	decide := func(s string) scorer.Outcome {
		if s == slow {
			return scorer.TimedOut
		}
		return scorer.Accepted
	}

	// execute
	got, _, err := scorer.Score(cases, 3, protocol.PerTurn, 20, rand.New(rand.NewPCG(1, 1)), impl(decide), rejectsSemicolons)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []protocol.Counterexample{{Outcome: protocol.Timeout, Input: slow}}
	if ces := got.Counterexamples(); !slices.Equal(ces, want) {
		t.Errorf("want only the timeout %+v, got %+v", want, ces)
	}
}

func TestScore_shouldRefuseALimitBelowOne(t *testing.T) {
	// assert: a limit of 0 would turn a failing sample into a pass.
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	cases, _, judge, acceptAll := lockedWrongCases()
	_, _, _ = scorer.Score(cases, 3, protocol.PerTurn, 0, rand.New(rand.NewPCG(1, 1)), acceptAll, judge)
}
