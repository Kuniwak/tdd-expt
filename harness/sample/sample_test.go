package sample_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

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
