package main

import (
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// typoSensitive builds oracles that all reject exactly the inputs containing
// a character a mutation may insert and a generated tree never contains.
func typoSensitive() oracle.Asks {
	ask := func(s string) (bool, error) { return !strings.ContainsAny(s, ";@&%｜（）＜＞，：　'"), nil }
	return oracle.Asks{ask, ask, ask, ask}
}

func TestEventInputs_shouldDrawTheModeStageInThePlansModes(t *testing.T) {
	// setup: the request of the mode stage after TypeScript is cut
	tl := tool{asks: typoSensitive(), plan: stage.PlanOf(stage.CutTypeScript)}
	e := compliance.Event{Turn: 1, Stage: stage.Mode}

	// execute
	got, err := tl.eventInputs(1001, e)
	fixed, err2 := tl.fixedInputs(1001, stage.Mode, nil)

	// assert
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	if len(got) == 0 || len(fixed) == 0 {
		t.Fatalf("want inputs, got %d and %d", len(got), len(fixed))
	}
	for _, in := range append(got, fixed...) {
		if in.mode == requirement.ModeTS {
			t.Fatalf("an input in the TypeScript mode after its cut: %+v", in)
		}
	}
}

func TestCounterexampleWant_shouldDecideATimeoutInThePlan(t *testing.T) {
	// setup: only TypeScript's oracle accepts a timed-out input. At the mode
	// stage of the full plan it is to accept; after TypeScript is cut it has
	// no requirement and leaves S.
	asks := oracle.Fixed(requirement.Verdicts{stage.TypeScript: true})
	ce := protocol.Counterexample{Outcome: protocol.Timeout, Input: "abc"}

	// execute
	full, err := tool{asks: asks}.counterexampleWant(stage.Mode, ce)
	cut, err2 := tool{asks: asks, plan: stage.PlanOf(stage.CutTypeScript)}.counterexampleWant(stage.Mode, ce)

	// assert
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	if full != requirement.Accept || cut != requirement.None {
		t.Errorf("want accept and none, got %v and %v", full, cut)
	}
}
