package compliance_test

import (
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

// fake evaluates snapshots from a table: commit -> evaluation.
func fake(table map[string]compliance.Evaluation) func(compliance.Snapshot, int) (compliance.Evaluation, error) {
	return func(s compliance.Snapshot, _ int) (compliance.Evaluation, error) { return table[s.Commit], nil }
}

func agreed(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func TestJudge_shouldTakeTheBaselineFromTheLastCallableSnapshotBeforeTheEvent(t *testing.T) {
	// setup: stage 1 (turn 0) ends agreeing on x; stage 2's request (turn 1)
	// defines x and y. The last snapshot of turn 0 is not callable, so the
	// baseline is the one before it; x is then not a gain, y is.
	turns := []compliance.Turn{{Stage: 1}, {Stage: 2}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 0}, {Commit: "c", Turn: 1}, {Commit: "d", Turn: 1}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed("x")},
		"b": {Callable: false},
		"c": {Callable: true, Agreed: agreed("x")},
		"d": {Callable: true, Agreed: agreed("x", "y")},
	})
	events := []compliance.Event{{Turn: 1, Stage: 2}}

	// execute: a test change at c, before the gain at d
	got, err := compliance.Judge(turns, ordered, events, [][]string{{"x", "y"}}, map[string]bool{"c": true}, eval)

	// assert
	if err != nil || len(got) != 1 || got[0].Class != compliance.TestFirst {
		t.Errorf("want [test-first], got %v (%v)", got, err)
	}
}

func TestJudge_shouldLeaveOutSnapshotsOfLaterStages(t *testing.T) {
	// setup: the request of stage 1 is never implemented at stage 1; the
	// agreement first appears at stage 2.
	turns := []compliance.Turn{{Stage: 1}, {Stage: 2}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 1}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed()},
		"b": {Callable: true, Agreed: agreed("x")},
	})
	events := []compliance.Event{{Turn: 0, Stage: 1}}

	// execute
	got, err := compliance.Judge(turns, ordered, events, [][]string{{"x"}}, map[string]bool{}, eval)

	// assert
	if err != nil || len(got) != 1 || got[0].Class != compliance.NoImplementation {
		t.Errorf("want [no-implementation], got %v (%v)", got, err)
	}
}

func TestJudge_shouldClassifyAnEventWithoutInputsAsNoImplementation(t *testing.T) {
	// setup: a counterexample without a defined requirement has an empty S
	// (assumption G19).
	turns := []compliance.Turn{{Stage: 1}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}}
	eval := fake(map[string]compliance.Evaluation{"a": {Callable: true, Agreed: agreed("x")}})

	// execute
	got, err := compliance.Judge(turns, ordered, []compliance.Event{{Turn: 0, Stage: 1}}, [][]string{nil}, map[string]bool{}, eval)

	// assert
	if err != nil || len(got) != 1 || got[0].Class != compliance.NoImplementation {
		t.Errorf("want [no-implementation], got %v (%v)", got, err)
	}
}

func TestJudge_shouldRestrictTheAgreementToTheEventsInputs(t *testing.T) {
	// setup: two events of one stage; the snapshot after the second one
	// gains only on the first one's input, which is no gain for the second.
	turns := []compliance.Turn{{Stage: 3}, {Stage: 3}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 1}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed()},
		"b": {Callable: true, Agreed: agreed("x")},
	})
	events := []compliance.Event{{Turn: 0, Stage: 3}, {Turn: 1, Stage: 3}}

	// execute
	got, err := compliance.Judge(turns, ordered, events, [][]string{{"x"}, {"z"}}, map[string]bool{"b": true}, eval)

	// assert: the first event's point is b, which changes tests (deemed)
	if err != nil || len(got) != 2 || got[0].Class != compliance.DeemedTestFirst || got[1].Class != compliance.NoImplementation {
		t.Errorf("want [deemed-test-first no-implementation], got %v (%v)", got, err)
	}
}

func TestJudge_shouldFindTheImplementationPointOnAnyCounterexampleSentAtOnce(t *testing.T) {
	// setup: the scoring of turn 0 at stage 42 sends x and y together (G58).
	// The agent writes a test, then fixes only y, the second one. Taking S
	// from the first counterexample alone would miss the implementation.
	ces := []protocol.Counterexample{{Outcome: protocol.AcceptRejected, Input: "x"}, {Outcome: protocol.AcceptRejected, Input: "y"}}
	turns := []compliance.Turn{{Stage: 42, CEs: ces}, {Stage: 42}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 1}, {Commit: "c", Turn: 1}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed()},
		"b": {Callable: true, Agreed: agreed()},
		"c": {Callable: true, Agreed: agreed("y")},
	})
	events := compliance.Events(turns)
	inputs := make([][]string, len(events))
	for i, e := range events {
		for _, ce := range e.CEs {
			inputs[i] = append(inputs[i], ce.Input)
		}
	}

	// execute
	got, err := compliance.Judge(turns, ordered, events, inputs, map[string]bool{"b": true}, eval)

	// assert: the request has no inputs here; the counterexample event is test-first
	want := []compliance.Judgment{{Class: compliance.NoImplementation}, {Class: compliance.TestFirst, Window: 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("want %v, got %v (%v)", want, got, err)
	}
}

func TestJudge_shouldGiveTheSizeOfTheWindowBeforeTheImplementationPoint(t *testing.T) {
	// setup: the event at turn 1 is followed by b (test), c (test), d (gain)
	turns := []compliance.Turn{{Stage: 1}, {Stage: 1}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 1}, {Commit: "c", Turn: 1}, {Commit: "d", Turn: 1}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed()},
		"b": {Callable: true, Agreed: agreed()},
		"c": {Callable: true, Agreed: agreed()},
		"d": {Callable: true, Agreed: agreed("x")},
	})
	events := []compliance.Event{{Turn: 1, Stage: 1}, {Turn: 0, Stage: 1}}

	// execute
	got, err := compliance.Judge(turns, ordered, events, [][]string{{"x"}, {"y"}}, map[string]bool{"b": true}, eval)

	// assert: the window of the first event is b and c; the second has no point
	if err != nil || got[0].Window != 2 || got[1].Window != 0 {
		t.Errorf("got %+v (%v)", got, err)
	}
	after := compliance.After(turns, ordered, events[0])
	if len(after) != 3 || after[0].Commit != "b" || after[2].Commit != "d" {
		t.Errorf("after: %+v", after)
	}
}

func TestRedInWindows_shouldCountTheWindowsWithAnObservedFailure(t *testing.T) {
	// setup: window 1 has a failing run at b; window 2 only passing runs;
	// window 3 has no observed run (unsupported framework); window 4 is
	// empty.
	obs := map[string][2]bool{"a": {true, false}, "b": {true, true}, "c": {true, false}, "d": {false, false}}
	red := func(commit string) (observed, failed bool) { o := obs[commit]; return o[0], o[1] }
	windows := [][]string{{"a", "b"}, {"c"}, {"d"}, {}}

	// execute
	got := compliance.RedInWindows(windows, red)

	// assert
	want := compliance.Red{TestFirst: 4, Observed: 2, Red: 1}
	if got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
	if s, ok := got.Share(); !ok || s != 0.5 {
		t.Errorf("share: %v %v", s, ok)
	}
	if _, ok := (compliance.Red{TestFirst: 1}).Share(); ok {
		t.Errorf("a share without an observed window")
	}
}
