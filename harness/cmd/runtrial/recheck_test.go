package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func rejectsAll(string, requirement.Mode) (scorer.Result, error) {
	return scorer.Result{Outcome: scorer.Rejected}, nil
}

func TestRecheck_shouldSendAnUnfixedCounterexampleAgainAtTheSameStageOnly(t *testing.T) {
	// setup
	r := &run{}
	ce := &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a"}
	r.remember(7, protocol.Result{Counterexample: ce})

	// execute and assert
	if got, _ := r.recheck(7, rejectsAll); got.Counterexample == nil || *got.Counterexample != *ce {
		t.Errorf("same stage: want the counterexample again, got %+v", got)
	}
	if got, _ := r.recheck(8, rejectsAll); got.Counterexample != nil {
		t.Errorf("next stage: want no recheck, got %+v", got)
	}
	r.remember(7, protocol.Result{})
	if got, _ := r.recheck(7, rejectsAll); got.Counterexample != nil {
		t.Errorf("after a pass: want no recheck, got %+v", got)
	}
}

func TestCounterexampleLimit_shouldSendTwentyAtStage42InEveryPhase(t *testing.T) {
	for _, phase := range []string{"pilot", "pilot-b", "calibration", "main"} {
		r := &run{phase: phase}
		if got := r.counterexampleLimit(stage.Mode); got != 20 {
			t.Errorf("%s: want 20 at stage 42, got %d", phase, got)
		}
		if got := r.counterexampleLimit(stage.Mode - 1); got != 1 {
			t.Errorf("%s: want 1 at stage 41, got %d", phase, got)
		}
	}
}
