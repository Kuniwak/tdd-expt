package compliance_test

import (
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

func j(c compliance.Class, testLast bool) compliance.Judgment {
	return compliance.Judgment{Class: c, TestLast: testLast}
}

func TestTallyOf_shouldCountTheFiveKinds(t *testing.T) {
	// setup
	js := []compliance.Judgment{
		j(compliance.TestFirst, false), j(compliance.TestFirst, false), j(compliance.DeemedTestFirst, false),
		j(compliance.NotTestFirst, true), j(compliance.NotTestFirst, false), j(compliance.NotTestFirst, false),
		j(compliance.NoImplementation, false),
	}

	// execute
	got := compliance.TallyOf(js)

	// assert
	want := compliance.Tally{TestFirst: 2, Deemed: 1, TestLast: 1, NoTest: 2, NoImplementation: 1}
	if got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
	if got.Judged() != 6 {
		t.Errorf("want 6 judged, got %d", got.Judged())
	}
}

func TestTallyRates_shouldMatchRatesAndBeUndefinedWithoutJudgedEvents(t *testing.T) {
	// setup
	tally := compliance.Tally{TestFirst: 2, Deemed: 1, TestLast: 1, NoTest: 4, NoImplementation: 3}

	// execute
	plus, minus, ok := tally.Rates()
	_, _, okEmpty := compliance.Tally{NoImplementation: 2}.Rates()

	// assert: the same denominators as rho (assumption G16)
	if !ok || plus != 3.0/8 || minus != 2.0/8 {
		t.Errorf("want 3/8 and 2/8, got %v %v %v", plus, minus, ok)
	}
	if okEmpty {
		t.Error("want undefined rates without judged events")
	}
}

func TestByStage_shouldTallyTheEventsOfEachStageInOrder(t *testing.T) {
	// setup
	events := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 2, Stage: 2}, {Turn: 3, Stage: 2}, {Turn: 5, Stage: 4}}
	js := []compliance.Judgment{j(compliance.TestFirst, false), j(compliance.NotTestFirst, true), j(compliance.DeemedTestFirst, false), j(compliance.NoImplementation, false)}

	// execute
	got := compliance.ByStage(events, js)

	// assert
	want := []compliance.StageTally{
		{Stage: 1, Tally: compliance.Tally{TestFirst: 1}},
		{Stage: 2, Tally: compliance.Tally{TestLast: 1, Deemed: 1}},
		{Stage: 4, Tally: compliance.Tally{NoImplementation: 1}},
	}
	if !slices.Equal(got, want) {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

func TestAroundCompaction_shouldPutTheEventsOfTheCompactionTurnBefore(t *testing.T) {
	// setup: the first compaction happens in turn 3. The event of turn 3 was
	// read before it; the events of later turns after it.
	events := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 3, Stage: 2}, {Turn: 4, Stage: 2}, {Turn: 6, Stage: 3}}
	js := []compliance.Judgment{j(compliance.TestFirst, false), j(compliance.TestFirst, false), j(compliance.NotTestFirst, false), j(compliance.DeemedTestFirst, false)}

	// execute
	before, after := compliance.AroundCompaction(events, js, 3)

	// assert
	if before != (compliance.Tally{TestFirst: 2}) || after != (compliance.Tally{NoTest: 1, Deemed: 1}) {
		t.Errorf("got before %+v, after %+v", before, after)
	}
}

func TestByKind_shouldTallyRequestsAndCounterexamplesApart(t *testing.T) {
	// setup: a request, two counterexample events, another request
	ce := []protocol.Counterexample{{Input: "x"}}
	events := []compliance.Event{{Stage: 1}, {Stage: 1, CEs: ce}, {Stage: 1, CEs: ce}, {Stage: 2}}
	js := []compliance.Judgment{j(compliance.TestFirst, false), j(compliance.NotTestFirst, true), j(compliance.DeemedTestFirst, false), j(compliance.NoImplementation, false)}

	// execute
	req, cex := compliance.ByKind(events, js)

	// assert
	if req != (compliance.Tally{TestFirst: 1, NoImplementation: 1}) || cex != (compliance.Tally{Deemed: 1, TestLast: 1}) {
		t.Errorf("got %+v and %+v", req, cex)
	}
}
