package testability_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

func TestQualityIn_shouldDecideOnlyTheModesOfThePlan(t *testing.T) {
	// setup: only TypeScript's oracle accepts, so after TypeScript is cut a
	// generated input has no requirement without a mode and is to reject in
	// the modes left.
	asks := oracle.Fixed(requirement.Verdicts{stage.TypeScript: true})
	ts, jsdoc := "typescript", "jsdoc"
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},                // no requirement after the cut
		{Input: "abc", NArgs: 2, Mode: &ts, Accepted: true},     // a mode the plan does not have
		{Input: "abc", NArgs: 2, Mode: &jsdoc, Accepted: false}, // to reject: agrees
	}

	// execute
	agreed, judged, err := testability.QualityIn(stage.PlanOf(stage.CutTypeScript), calls, stage.Mode, asks)
	agreedFull, judgedFull, errFull := testability.Quality(calls, stage.Mode, asks)

	// assert
	if err != nil || agreed != 1 || judged != 1 {
		t.Errorf("after the cut: want 1 of 1, got %d of %d (%v)", agreed, judged, err)
	}
	if errFull != nil || agreedFull != 3 || judgedFull != 3 {
		t.Errorf("full plan: want 3 of 3, got %d of %d (%v)", agreedFull, judgedFull, errFull)
	}
}
