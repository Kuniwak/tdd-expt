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
	interventions, limits, err := turnCounts(strings.NewReader(turns))

	// assert
	if err != nil || interventions != 1 || limits != 1 {
		t.Errorf("got %d, %d, %v; want 1, 1", interventions, limits, err)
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
