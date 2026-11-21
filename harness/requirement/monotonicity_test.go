package requirement_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"pgregory.net/rapid"
)

// drawInput draws a modeless input at a random stage up to the mode stage.
// Elements are drawn near the stage so that inputs whose elements are all
// introduced, and hence may require Accept, are common.
func drawInput(t *rapid.T) requirement.Input {
	k := rapid.IntRange(1, stage.Mode).Draw(t, "stage")
	n := rapid.IntRange(0, 4).Draw(t, "n")
	elements := make([]requirement.Element, n)
	for i := range elements {
		lastIntroduced := min(stage.LastSyntax, k)
		if lastIntroduced < stage.LastSyntax && rapid.Bool().Draw(t, "notYetIntroduced") {
			elements[i] = requirement.Element(rapid.IntRange(lastIntroduced+1, stage.LastSyntax).Draw(t, "late"))
		} else {
			elements[i] = requirement.Element(rapid.IntRange(1, lastIntroduced).Draw(t, "introduced"))
		}
	}
	return requirement.Input{
		Stage:     k,
		Generated: rapid.Bool().Draw(t, "generated"),
		Use:       elements,
		Verdicts: requirement.Verdicts{
			stage.JSDoc:      rapid.Bool().Draw(t, "jsdoc"),
			stage.Closure:    rapid.Bool().Draw(t, "closure"),
			stage.JSDuck:     rapid.Bool().Draw(t, "jsduck"),
			stage.TypeScript: rapid.Bool().Draw(t, "ts"),
		},
	}
}

// formal-plan.md 1.4: for modeless calls and k <= k' <= 42, Accept and Reject
// at stage k stay Accept and Reject at stage k'.
func TestDecide_shouldBeMonotoneForModelessCallsUpToModeStage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// setup
		in := drawInput(t)
		later := in
		later.Stage = rapid.IntRange(in.Stage, stage.Mode).Draw(t, "later")

		// execute
		now := requirement.Decide(in)
		then := requirement.Decide(later)

		// assert
		if now != requirement.None && now != then {
			t.Fatalf("stage %d gave %v but stage %d gave %v", in.Stage, now, later.Stage, then)
		}
	})
}
