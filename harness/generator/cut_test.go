package generator_test

import (
	"os"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// formal-plan.md 1.5 requirement 6 for the language of the mode and
// deletion stages after a cut of 3.4: that of the plan's last syntax stage
// (stage.Plan.Syntax), a part of the language checked at stage 42. The
// least use set of a string of the full language is in every part that has
// the string, so no ambiguity is expected; the enumeration checks it.
func TestGenerator_shouldDefineUseUniquelyInTheLanguageLeftByACut(t *testing.T) {
	// setup
	maxSize := 5
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		maxSize = 4
	}

	for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		t.Run(c.String(), func(t *testing.T) {
			// execute
			k := stage.PlanOf(c).Syntax(stage.Mode)
			got := generator.FindAmbiguities(k, maxSize)
			reserved := generator.FindReservedAmbiguities(k, maxSize-1)

			// assert
			for _, a := range append(got, reserved...) {
				t.Errorf("%q has use sets %v", a.Input, a.Uses)
			}
		})
	}
}
