package scorer_test

import (
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
)

func TestRecheck(t *testing.T) {
	rejectedA := &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a"}
	acceptedB := &protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "b;"}
	timedOut := &protocol.Counterexample{Outcome: protocol.Timeout, Input: "c"}
	testCases := map[string]struct {
		prev *protocol.Counterexample
		got  scorer.Outcome
		want *protocol.Counterexample
	}{
		"still rejects an input it must accept": {prev: rejectedA, got: scorer.Rejected, want: rejectedA},
		"now accepts it (fixed)":                {prev: rejectedA, got: scorer.Accepted, want: nil},
		"still accepts an input it must reject": {prev: acceptedB, got: scorer.Accepted, want: acceptedB},
		"now rejects it (fixed)":                {prev: acceptedB, got: scorer.Rejected, want: nil},
		"still times out":                       {prev: timedOut, got: scorer.TimedOut, want: timedOut},
		"no longer times out":                   {prev: timedOut, got: scorer.Accepted, want: nil},
		"now times out on the old input":        {prev: rejectedA, got: scorer.TimedOut, want: &protocol.Counterexample{Outcome: protocol.Timeout, Input: "a"}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			r, err := scorer.Recheck(protocol.Result{Counterexample: tc.prev}, impl(func(string) scorer.Outcome { return tc.got }))

			// assert
			if err != nil {
				t.Fatal(err)
			}
			got := r.Counterexample
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Errorf("want %+v, got %+v", tc.want, got)
			}
		})
	}
}

func TestRecheck_shouldNotRecheckAnUncallableImplementation(t *testing.T) {
	// setup: an uncallable counterexample has no input; scoring a new sample
	// finds the same failure at its first call.
	prev := &protocol.Counterexample{Outcome: protocol.Uncallable, Error: "boom"}
	called := false

	// execute
	got, err := scorer.Recheck(protocol.Result{Counterexample: prev}, func(string, requirement.Mode) (scorer.Result, error) { called = true; return scorer.Result{}, nil })

	// assert
	if err != nil || got.Counterexample != nil || called {
		t.Errorf("want no recheck, got %+v, called %v", got, called)
	}
}

// byInput returns a fake parse deciding each input from the map.
func byInput(outcomes map[string]scorer.Outcome) scorer.Call {
	return impl(func(s string) scorer.Outcome { return outcomes[s] })
}

func TestRecheck_shouldSendAgainEveryCounterexampleStillWrong(t *testing.T) {
	// setup
	a := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a"}
	b := protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "b;"}
	c := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "c"}
	prev := protocol.Several([]protocol.Counterexample{a, b, c})
	testCases := map[string]struct {
		outcomes map[string]scorer.Outcome
		want     []protocol.Counterexample
	}{
		"all still wrong are sent again in order": {
			outcomes: map[string]scorer.Outcome{"a": scorer.Rejected, "b;": scorer.Accepted, "c": scorer.Rejected},
			want:     []protocol.Counterexample{a, b, c},
		},
		"the fixed ones are left out": {
			outcomes: map[string]scorer.Outcome{"a": scorer.Accepted, "b;": scorer.Accepted, "c": scorer.Accepted},
			want:     []protocol.Counterexample{b},
		},
		"all fixed lets the sample be scored": {
			outcomes: map[string]scorer.Outcome{"a": scorer.Accepted, "b;": scorer.Rejected, "c": scorer.Accepted},
			want:     nil,
		},
		"a timeout ends the recheck with it alone": {
			outcomes: map[string]scorer.Outcome{"a": scorer.Rejected, "b;": scorer.TimedOut, "c": scorer.Rejected},
			want:     []protocol.Counterexample{{Outcome: protocol.Timeout, Input: "b;"}},
		},
		"an uncallable parse ends the recheck with it alone": {
			outcomes: map[string]scorer.Outcome{"a": scorer.Uncallable},
			want:     []protocol.Counterexample{{Outcome: protocol.Uncallable}},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := scorer.Recheck(prev, byInput(tc.outcomes))

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if ces := got.Counterexamples(); !slices.Equal(ces, tc.want) {
				t.Errorf("want %+v, got %+v", tc.want, ces)
			}
		})
	}
}
