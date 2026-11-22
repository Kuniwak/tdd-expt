package sample_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// typoSensitive builds oracles that all reject exactly the inputs containing
// a character a mutation may insert and a generated tree never contains.
func typoSensitive() oracle.Asks {
	ask := func(s string) (bool, error) { return !strings.ContainsAny(s, ";@&%｜（）＜＞，：　'"), nil }
	return oracle.Asks{ask, ask, ask, ask}
}

func TestDraw_shouldDrawTheSizesAndRequirements(t *testing.T) {
	testCases := map[string]struct {
		k     int
		scope protocol.Scope
		size  sample.Size
	}{
		"per turn":  {k: 5, scope: protocol.PerTurn, size: sample.PerTurnSize},
		"milestone": {k: 19, scope: protocol.Milestone, size: sample.MilestoneSize},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			cases, rep, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), tc.k, tc.scope, typoSensitive())

			// assert
			if err != nil {
				t.Fatal(err)
			}
			accept, reject := 0, 0
			seen := map[string]bool{}
			for _, c := range cases {
				switch c.Want {
				case requirement.Accept:
					accept++
				case requirement.Reject:
					reject++
				}
				if seen[c.Input] {
					t.Errorf("duplicate input %q", c.Input)
				}
				seen[c.Input] = true
			}
			if accept != tc.size.Valid || reject != tc.size.Invalid || rep.Filled != 0 {
				t.Errorf("want %d accept and %d reject, got %d and %d (report %+v)", tc.size.Valid, tc.size.Invalid, accept, reject, rep)
			}
		})
	}
}

func TestDraw_shouldFillMissingInvalidInputsWithValidOnes(t *testing.T) {
	// setup: every input is accepted, so no mutation is invalid.
	asks := oracle.Fixed(requirement.Verdicts{stage.JSDoc: true, stage.Closure: true, stage.JSDuck: true, stage.TypeScript: true})

	// execute
	cases, rep, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), 5, protocol.PerTurn, asks)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 100 || rep.Filled != 25 {
		t.Errorf("want 100 cases with 25 filled, got %d with %d", len(cases), rep.Filled)
	}
}

func TestDraw_shouldFailWhenNoValidInputExists(t *testing.T) {
	// setup
	asks := oracle.Fixed(requirement.Verdicts{})

	// execute
	_, _, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), 5, protocol.PerTurn, asks)

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestDraw_perTurnInputsShouldUseTheStagesElement(t *testing.T) {
	// execute
	cases, _, err := sample.Draw(rand.New(rand.NewPCG(2, 2)), 20, protocol.PerTurn, typoSensitive())

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Tree != nil && !slices.Contains(c.Tree.Use(), requirement.Element(20)) {
			t.Errorf("per-turn input %q lacks element 20", c.Input)
		}
	}
}

func TestDraw_modeCallsShouldFollowTheModesOracle(t *testing.T) {
	// setup: the Closure oracle also rejects every union; the others accept
	// every generated input.
	asks := typoSensitive()
	base := asks[stage.Closure]
	asks[stage.Closure] = func(s string) (bool, error) {
		ok, err := base(s)
		return ok && !strings.Contains(s, "|"), err
	}

	// execute
	cases, _, err := sample.Draw(rand.New(rand.NewPCG(3, 3)), stage.Mode, protocol.Milestone, asks)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	rejectedInClosure := 0
	for _, c := range cases {
		if c.Tree == nil {
			continue
		}
		union := strings.Contains(c.Input, "|")
		switch {
		case c.Mode == requirement.ModeClosure && union:
			if c.Want != requirement.Reject {
				t.Errorf("%q in closure mode: want reject, got %v", c.Input, c.Want)
			}
			rejectedInClosure++
		case c.Want != requirement.Accept:
			t.Errorf("%q in mode %v: want accept, got %v", c.Input, c.Mode, c.Want)
		}
	}
	if rejectedInClosure == 0 {
		t.Error("want some generated unions rejected in closure mode")
	}
}

func TestDraw_shouldStopAfterTwiceNMaxAttemptsWhenNoInputIsKept(t *testing.T) {
	// setup
	asks := oracle.Fixed(requirement.Verdicts{})

	// execute
	_, rep, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), 5, protocol.PerTurn, asks)

	// assert: N_max = 100 * 100 attempts, then N_max more to fill
	if err == nil || rep.Attempts != 2*100*100 {
		t.Errorf("want an error after 20000 attempts, got %v after %d", err, rep.Attempts)
	}
}

// phased returns oracles that reject every input for the first n judgments
// and then follow next, given the 1-based index of the judgment.
func phased(n int, next func(i int, s string) bool) oracle.Asks {
	i := 0
	var last bool
	var asks oracle.Asks
	for _, d := range stage.Dialects {
		asks[d] = func(s string) (bool, error) {
			if d == stage.Dialects[0] {
				i++
				last = i > n && next(i, s)
			}
			return last, nil
		}
	}
	return asks
}

func TestDraw_shouldDrawNoInvalidInputAfterNMaxAttempts(t *testing.T) {
	// setup: nothing is kept in the first N_max = 10000 attempts (one
	// judgment each). Afterwards every other judgment accepts a typo-free
	// input, so a mutation of an accepted base is rejected by all.
	// One more attempt would keep an invalid input only if it draws the
	// invalid category and a typo-free base (about 1 seed in 6), so 40 seeds
	// are tried; which seeds do so changes with the generator's draws.
	for seed := uint64(1); seed <= 40; seed++ {
		asks := phased(10000, func(i int, s string) bool {
			ok, _ := typoSensitive()[0](s)
			return i%2 == 1 && ok
		})

		// execute
		cases, rep, err := sample.Draw(rand.New(rand.NewPCG(seed, 1)), 5, protocol.PerTurn, asks)

		// assert: the 25 invalid slots are filled with valid inputs
		if err != nil {
			t.Fatal(err)
		}
		reject := 0
		for _, c := range cases {
			if c.Want == requirement.Reject {
				reject++
			}
		}
		if len(cases) != 100 || reject != 0 || rep.Filled != 25 {
			t.Errorf("seed %d: want 100 valid cases with 25 filled, got %d cases with %d invalid and %d filled", seed, len(cases), reject, rep.Filled)
		}
	}
}

func TestDraw_shouldFailWhenTheSampleFallsShort(t *testing.T) {
	// setup: only the first 120 judgments accept, so fewer than 100 but more
	// than 50 inputs are drawn (66 with this seed).
	i := 0
	ask := func(string) (bool, error) { i++; return i <= 4*120, nil }

	// execute
	_, _, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), 5, protocol.PerTurn, oracle.Asks{ask, ask, ask, ask})

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestDraw_perTurnInputsOfTheLastSyntaxStageShouldUseItsElement(t *testing.T) {
	// execute
	cases, _, err := sample.Draw(rand.New(rand.NewPCG(2, 2)), stage.LastSyntax, protocol.PerTurn, typoSensitive())

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Tree != nil && !slices.Contains(c.Tree.Use(), requirement.Element(stage.LastSyntax)) {
			t.Errorf("per-turn input %q lacks element %d", c.Input, stage.LastSyntax)
		}
	}
}

func TestDraw_shouldMutateOneCharacterInputs(t *testing.T) {
	// setup: for the first 9000 judgments only one-letter names are valid,
	// so every invalid input is a mutation of a one-character input; then
	// every input is accepted and no mutation is invalid.
	i := 0
	var last bool
	var asks oracle.Asks
	for _, d := range stage.Dialects {
		asks[d] = func(s string) (bool, error) {
			if d == stage.Dialects[0] {
				i++
				rs := []rune(s)
				last = i > 9000 || len(rs) == 1 && unicode.IsLetter(rs[0])
			}
			return last, nil
		}
	}

	// execute
	cases, rep, err := sample.Draw(rand.New(rand.NewPCG(1, 1)), 1, protocol.PerTurn, asks)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	reject := 0
	for _, c := range cases {
		if c.Want == requirement.Reject {
			reject++
		}
	}
	if reject != 25 || rep.Filled != 0 {
		t.Errorf("want 25 invalid inputs and none filled, got %d and %d filled", reject, rep.Filled)
	}
}
