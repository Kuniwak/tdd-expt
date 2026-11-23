package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/protocol"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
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

func TestEventInputs_shouldTakeTheOppositeOfEachWrongAnswer(t *testing.T) {
	// setup: a counterexample event with every counterexample it sent; an
	// input wrongly rejected is to accept, one wrongly accepted to reject.
	e := compliance.Event{Turn: 3, Stage: 42, CEs: []protocol.Counterexample{
		{Outcome: protocol.AcceptRejected, Input: "a"},
		{Outcome: protocol.RejectAccepted, Input: "b;", Mode: requirement.ModeClosure},
	}}

	// execute
	got, err := tool{}.eventInputs(1, e)

	// assert
	want := []input{{"a", requirement.ModeNone, requirement.Accept}, {"b;", requirement.ModeClosure, requirement.Reject}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("want %+v, got %+v (%v)", want, got, err)
	}
}

func fakeParse(outcomes map[string]scorer.Outcome) func(string, requirement.Mode) (scorer.Result, error) {
	return func(in string, _ requirement.Mode) (scorer.Result, error) {
		return scorer.Result{Outcome: outcomes[in]}, nil
	}
}

func TestAgreement_shouldCountATimedOutInputAsNotAgreedAndGoOn(t *testing.T) {
	// setup: one input of the stage loops forever before the fix (independent
	// audit 4, finding 1; assumption G39). The other events' inputs still count.
	inputs := []input{{in: "loop", want: requirement.Reject}, {in: "a", want: requirement.Accept}, {in: "b(", want: requirement.Reject}}
	parse := fakeParse(map[string]scorer.Outcome{"loop": scorer.TimedOut, "a": scorer.Accepted, "b(": scorer.Uncallable})

	// execute
	got, err := agreement("", parse, inputs)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got.Callable || len(got.Agreed) != 1 || !got.Agreed[inputs[1].key()] {
		t.Errorf("got %+v, want callable with only %q agreed", got, "a")
	}
}

func TestAgreement_shouldLeaveOutASnapshotWhoseModuleDoesNotLoad(t *testing.T) {
	// setup
	inputs := []input{{in: "a", want: requirement.Accept}}
	parse := fakeParse(map[string]scorer.Outcome{"a": scorer.Uncallable})

	// execute
	got, err := agreement("SyntaxError: x", parse, inputs)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Callable {
		t.Errorf("got %+v, want not callable", got)
	}
}

func TestSplitInputs_shouldDealEveryInputToAtMostNChunks(t *testing.T) {
	// setup
	inputs := []input{{in: "a"}, {in: "b"}, {in: "c"}, {in: "d"}, {in: "e"}}

	// execute
	got := splitInputs(inputs, 4)

	// assert
	var all []string
	for _, c := range got {
		if len(c) == 0 {
			t.Errorf("empty chunk in %v", got)
		}
		for _, in := range c {
			all = append(all, in.in)
		}
	}
	slices.Sort(all)
	if len(got) != 4 || !slices.Equal(all, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf("got %v", got)
	}
	if few := splitInputs(inputs[:2], 4); len(few) != 2 {
		t.Errorf("got %d chunks for 2 inputs, want 2", len(few))
	}
}

func TestMergeEvaluations_shouldJoinTheAgreementsOfLoadedChunks(t *testing.T) {
	// setup
	a := compliance.Evaluation{Callable: true, Agreed: map[string]bool{"x": true}}
	b := compliance.Evaluation{Callable: true, Agreed: map[string]bool{"y": true}}

	// execute
	got := mergeEvaluations([]compliance.Evaluation{a, b})
	notLoaded := mergeEvaluations([]compliance.Evaluation{a, {}})

	// assert
	if !got.Callable || len(got.Agreed) != 2 || !got.Agreed["x"] || !got.Agreed["y"] {
		t.Errorf("got %+v", got)
	}
	if notLoaded.Callable {
		t.Errorf("got %+v, want not callable when a chunk did not load", notLoaded)
	}
}

func TestWithoutGroup_shouldHideTheRecordPath(t *testing.T) {
	// setup: the record path names the group (blinding, verification after
	// the fourth audit, finding C).
	rec := "../runs/pilot/pair3/attempt1/C"
	err := errors.New("git --git-dir ../runs/pilot/pair3/attempt1/C/harness/snap.git show: exit status 128")

	// execute
	got := withoutGroup(err, "3", "attempt1", rec)

	// assert
	if strings.Contains(got.Error(), "/C") || !strings.Contains(got.Error(), "pair 3 attempt1") {
		t.Errorf("got %q", got)
	}
}
