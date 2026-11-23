package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func TestDeniedFetches_shouldCountTheDeniedPackages(t *testing.T) {
	// setup
	log := `{"msg":"listening"}
{"msg":"forward","package":"typescript"}
{"msg":"denied","package":"catharsis"}
{"msg":"denied","package":"jsdoctypeparser"}
`
	// execute
	got, err := deniedFetches(strings.NewReader(log))

	// assert
	if err != nil || got != 2 {
		t.Errorf("got %d, %v; want 2", got, err)
	}
}

func TestHookDurations_shouldSubtractTheStartFromTheEnd(t *testing.T) {
	// setup: tool id, tool name, start and end in nanoseconds
	tsv := "a\tBash\t1000\t3000\nb\tEdit\t5000\t5500\n"

	// execute
	got, err := hookDurations(strings.NewReader(tsv))

	// assert
	if err != nil || !slices.Equal(got, []time.Duration{2000, 500}) {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestTurnCounts_shouldCountInterventionsAndUsageLimits(t *testing.T) {
	// setup
	turns := `{"Stage":1,"Interrupted":true,"Turn":{"Interrupted":true}}
{"Stage":1,"Interrupted":false,"Turn":{"LimitedUntil":"2026-11-22T12:00:00Z"}}
{"Stage":2,"Interrupted":false,"Turn":{"LimitedUntil":null}}
`
	// execute
	got, err := turnCounts(strings.NewReader(turns))

	// assert
	if err != nil || got.interventions != 1 || got.limits != 1 {
		t.Errorf("got %+v, %v; want 1, 1", got, err)
	}
}

func TestParseDurations_shouldKeepTheAnsweredCalls(t *testing.T) {
	// setup: outcomes 0 accepted, 1 rejected, 2 timed out
	score := `{"records":[{"Result":{"Outcome":0,"Duration":100}},{"Result":{"Outcome":1,"Duration":200}},{"Result":{"Outcome":2,"Duration":0}}]}`

	// execute
	got, err := parseDurations(strings.NewReader(score))

	// assert
	if err != nil || !slices.Equal(got, []time.Duration{100, 200}) {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestPeakUsage_shouldTakeTheLargestWorkDirectory(t *testing.T) {
	// setup
	usage := `{"stage":1,"work_kb":"100","work_inodes":"10"}
{"stage":2,"work_kb":"300","work_inodes":"5"}
`
	// execute
	kb, inodes, err := peakUsage(strings.NewReader(usage))

	// assert
	if err != nil || kb != 300 || inodes != 10 {
		t.Errorf("got %d, %d, %v; want 300, 10", kb, inodes, err)
	}
}

func TestCollect_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: the records of pair 4 are missing; the error must not show the
	// record's path, whose last element is the group (blinding, G42;
	// independent audit).
	runs := t.TempDir()

	// execute
	_, err := collect(runs, []dataset.Accepted{{Pair: "4", Type: "b", Attempt: "attempt1"}})

	// assert
	if err == nil || strings.Contains(err.Error(), "/T") || !strings.Contains(err.Error(), "pair 4 attempt1") {
		t.Errorf("want an error naming pair 4 attempt1 only, got %v", err)
	}
}

func TestMentionLine_shouldGiveOnlyTheCountUnlessAskedForTheTrials(t *testing.T) {
	// setup: during the pilot only the count is looked at; the trials are
	// read after the decision and the parameters (G25; independent audit)
	r := pooled{mentions: 2, mentionTrials: []string{"pair1/attempt1", "pair3/attempt2"}}

	// execute
	count, list := mentionLine(r, false), mentionLine(r, true)

	// assert
	if strings.Contains(count, "pair1") || !strings.Contains(count, "2") {
		t.Errorf("got %q", count)
	}
	if !strings.Contains(list, "pair1/attempt1") || !strings.Contains(list, "pair3/attempt2") {
		t.Errorf("got %q", list)
	}
}

func TestTurnCounts_shouldReadTheRetryTimeOfEachTurn(t *testing.T) {
	// setup: durations in nanoseconds, as turns.jsonl has them
	turns := `{"Stage":1,"Turn":{"Wall":60000000000,"RetryWait":10000000000}}
{"Stage":1,"Turn":{"Wall":30000000000}}
{"Stage":2,"Turn":{"Wall":10000000000,"RetryWait":2000000000}}
`
	// execute
	got, err := turnCounts(strings.NewReader(turns))

	// assert
	if err != nil || got.turns != 3 || got.wall != 100*time.Second || !slices.Equal(got.retries, []time.Duration{10 * time.Second, 2 * time.Second}) {
		t.Errorf("got %+v, %v; want 3 turns of 100 seconds, with retries of 10 and 2 seconds", got, err)
	}
}

func TestRetryLine_shouldPoolTheRetryTimeOverTurnsAndTrials(t *testing.T) {
	// setup: two trials of 4 turns and 200 seconds in all; the first has
	// retries of 10 and 2 seconds, the second of 8 seconds
	var o others
	o.addTurns(turnStats{turns: 2, wall: 100 * time.Second, retries: []time.Duration{10 * time.Second, 2 * time.Second}})
	o.addTurns(turnStats{turns: 2, wall: 100 * time.Second, retries: []time.Duration{8 * time.Second}})

	// execute
	got := o.retryLine()

	// assert: no group, only the pooled distribution (G115)
	want := "API retries (RetryWait, G115): 3 of 4 turns; per turn with retries median 8s, 90% 8s, max 10s; per trial median 8s, max 12s; total 20s, 10.0% of the turns' wall time"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestTurnCounts_shouldCountTheResumesAndTheLimitsWithoutAResetTime(t *testing.T) {
	// setup: a usage limit without its reset time, an hour's wait, and two
	// resumes, the first limited again (G127)
	turns := `{"Stage":3,"Message":"x","Turn":{"LimitedUntil":"2026-11-22T12:00:00Z","ResetUnknown":true}}
{"Stage":3,"Message":"続けてください。","Turn":{"LimitedUntil":"2026-11-22T13:00:00Z","ResetUnknown":true}}
{"Stage":3,"Message":"続けてください。","Turn":{}}
`
	// execute
	got, err := turnCounts(strings.NewReader(turns))

	// assert
	if err != nil || got.limits != 2 || got.unknownResets != 2 || got.resumes != 2 {
		t.Errorf("got %+v, %v; want 2 limits, 2 without a reset time, and 2 resumes", got, err)
	}
}

func TestResumeLine_shouldPoolTheResumesOverTrials(t *testing.T) {
	// setup: two trials with 3 and 1 resumes, one limit without a reset time
	var o others
	o.addTurns(turnStats{turns: 5, limits: 3, unknownResets: 1, resumes: 3})
	o.addTurns(turnStats{turns: 2, limits: 1, resumes: 1})

	// execute
	got := o.resumeLine()

	// assert: no group, only pooled counts (G127)
	want := "usage limits without a reset time (G127): 1 turns; turns resumed with 続けてください。: 4, per trial max 3"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}
