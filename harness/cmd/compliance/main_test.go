package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
)

func TestRequestInputs_shouldKeepOnlyTheAcceptedInputsWhenThereAreAny(t *testing.T) {
	// setup: stage 1's sample has valid and invalid inputs. A placeholder
	// that throws on everything agrees on the invalid ones from an empty
	// baseline; that is not an implementation of the request (assumption G31).
	cases := []sample.Case{
		{Input: "a", Want: requirement.Accept},
		{Input: "a<", Want: requirement.Reject},
	}

	// execute
	got := requestInputs(1, cases)

	// assert
	if len(got) != 1 || got[0].in != "a" {
		t.Errorf("want only the accepted input, got %+v", got)
	}
}

func TestRequestInputs_shouldKeepTheRejectedInputsWhenNoneIsAccepted(t *testing.T) {
	// setup: a stage whose request only newly rejects inputs
	cases := []sample.Case{{Input: "a<", Want: requirement.Reject}}

	// execute
	got := requestInputs(1, cases)

	// assert
	if len(got) != 1 {
		t.Errorf("want the rejected input kept, got %+v", got)
	}
}

func TestRequestInputs_shouldKeepTheInputsToRejectInAModeAtStage42(t *testing.T) {
	// setup: stage 42 newly defines calls in a mode; most of what it newly
	// requires is rejecting in a mode, while the inputs to accept were
	// mostly accepted already (independent audit 3, finding 4; G31 amended).
	cases := []sample.Case{
		{Input: "a", Mode: requirement.ModeTS, Want: requirement.Accept},
		{Input: "*", Mode: requirement.ModeClosure, Want: requirement.Reject},
	}

	// execute
	got := requestInputs(42, cases)

	// assert
	if len(got) != 2 {
		t.Errorf("want both inputs, got %+v", got)
	}
}
