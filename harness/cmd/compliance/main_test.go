package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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

func TestWithoutGroup_shouldHideTheAbsoluteRecordPath(t *testing.T) {
	// setup: git names the record by its absolute path
	rec := "../runs/pilot/pair3/attempt1/C"
	abs, _ := filepath.Abs(rec)
	err := errors.New("git --git-dir " + abs + "/harness/snap.git show: exit status 128")

	// execute
	got := withoutGroup(err, rec)

	// assert
	if strings.Contains(got.Error(), "/C") {
		t.Errorf("got %q", got)
	}
}

func TestWithoutGroup_shouldHideTheRecordPath(t *testing.T) {
	// setup: the record path names the group (blinding, verification after
	// the fourth audit, finding C).
	rec := "../runs/pilot/pair3/attempt1/C"
	err := errors.New("git --git-dir ../runs/pilot/pair3/attempt1/C/harness/snap.git show: exit status 128")

	// execute
	got := withoutGroup(err, rec)

	// assert
	if strings.Contains(got.Error(), "/C") || !strings.Contains(got.Error(), "pair 3 attempt1") {
		t.Errorf("got %q", got)
	}
}

func TestUnionInputs_shouldKeepEachKeyOnce(t *testing.T) {
	// setup: an input of S is also in the milestone sample
	a := []input{{"x", requirement.ModeNone, requirement.Accept}}
	b := []input{{"x", requirement.ModeNone, requirement.Accept}, {"x", requirement.ModeTS, requirement.Reject}, {"y", requirement.ModeNone, requirement.Reject}}

	// execute
	got := unionInputs(a, b)

	// assert
	if len(got) != 3 || got[0] != a[0] || got[1] != b[1] || got[2] != b[2] {
		t.Errorf("got %+v", got)
	}
}

func TestBreakdown_shouldReportTheKindsByStageAndAroundCompaction(t *testing.T) {
	// setup: three events; the first compaction in turn 2 of 4 turns
	events := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 1, Stage: 1}, {Turn: 3, Stage: 2}}
	js := []compliance.Judgment{{Class: compliance.TestFirst}, {Class: compliance.NotTestFirst, TestLast: true}, {Class: compliance.NotTestFirst}}

	// execute
	got := breakdown(events, js, []int{2, 3}, 4, 4)

	// assert
	if got.Kinds != (kinds{TestFirst: 1, TestLast: 1, NoTest: 1}) {
		t.Errorf("kinds: %+v", got.Kinds)
	}
	if len(got.ByStage) != 2 || got.ByStage[0].Stage != 1 || *got.ByStage[0].RhoPlus != 0.5 || *got.ByStage[1].RhoMinus != 0 {
		t.Errorf("by stage: %+v", got.ByStage)
	}
	c := got.Compaction
	if !c.Consistent || !slices.Equal(c.Turns, []int{2, 3}) || c.Before.Judged != 2 || c.After == nil || c.After.NoTest != 1 || *c.After.RhoPlus != 0 {
		t.Errorf("compaction: %+v", c)
	}
}

func TestBreakdown_shouldLeaveTheComparisonOutWithoutACompactionOrWhenTurnsDoNotMatch(t *testing.T) {
	// setup
	events := []compliance.Event{{Turn: 0, Stage: 1}}
	js := []compliance.Judgment{{Class: compliance.NoImplementation}}

	// execute
	none := breakdown(events, js, nil, 1, 1)
	mismatch := breakdown(events, js, []int{0}, 2, 1)

	// assert: no judged event gives no rate
	if none.Compaction.After != nil || none.Compaction.Before == nil || none.Compaction.Before.RhoPlus != nil || none.ByStage[0].RhoPlus != nil {
		t.Errorf("none: %+v", none.Compaction)
	}
	if mismatch.Compaction.Consistent || mismatch.Compaction.Before != nil || mismatch.Compaction.After != nil {
		t.Errorf("mismatch: %+v", mismatch.Compaction)
	}
}

func TestEventResult_shouldNameTheSplitOfNotTestFirst(t *testing.T) {
	// execute
	last := afterPoint(compliance.Judgment{Class: compliance.NotTestFirst, TestLast: true})
	none := afterPoint(compliance.Judgment{Class: compliance.NotTestFirst})
	first := afterPoint(compliance.Judgment{Class: compliance.TestFirst})

	// assert
	if last != "test-last" || none != "no-test" || first != "" {
		t.Errorf("got %q %q %q", last, none, first)
	}
}

func TestRefactoringResult_shouldGiveTheShareOfEachStageOrNull(t *testing.T) {
	// setup
	total := compliance.Refactoring{BodyEdits: 5, Judged: 4, Preserving: 1}
	stages := []compliance.StageRefactoring{{Stage: 1, Refactoring: compliance.Refactoring{BodyEdits: 1}}, {Stage: 2, Refactoring: total}}

	// execute
	got := refactoringResult(total, stages)

	// assert
	if got.BodyEdits != 5 || got.Judged != 4 || got.Preserving != 1 || *got.Share != 0.25 {
		t.Errorf("total: %+v", got)
	}
	if len(got.ByStage) != 2 || got.ByStage[0].Share != nil || got.ByStage[1].Stage != 2 || *got.ByStage[1].Share != 0.25 {
		t.Errorf("by stage: %+v", got.ByStage)
	}
}

func TestGranularityResult_shouldNameTheFields(t *testing.T) {
	// setup
	m, sd := 2.0, 0.5
	g := compliance.Granularity{TestRuns: 3, CheckRuns: 1, Episodes: 2, Unverified: 4, Median: &m, SD: &sd}

	// execute
	got := granularityResult(g)

	// assert
	want := granularity{TestRuns: 3, CheckRuns: 1, Episodes: 2, Unverified: 4, Median: &m, SD: &sd}
	if got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

// trialDir makes runs/pair<N>/attempt1/<group> in a temporary directory.
func trialDir(t *testing.T, group string) string {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "runs", "pair4", "attempt1", group)
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	return rec
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWriteResults_shouldKeepTheDecisionWhenTheSecondaryResultsFail(t *testing.T) {
	// setup: the secondary results fail after the judgment (independent
	// audit: their failure must not take the decision of pilot a with it).
	rec := trialDir(t, "T")
	decision := map[string]any{"rho_plus": 0.5, "rho_minus": 0.25, "did_tdd_plus": true, "did_tdd_minus": false, "unjudgeable": false}

	// execute
	secErr, err := writeResults(rec, decision, func() (map[string]any, error) {
		return nil, errors.New("read " + rec + "/transcript.jsonl: bad line")
	})

	// assert
	if err != nil || secErr == nil {
		t.Fatalf("want only a secondary error, got %v, %v", secErr, err)
	}
	got := readJSON(t, filepath.Join(rec, "compliance.json"))
	if got["did_tdd_plus"] != true || got["rho_minus"] != 0.25 {
		t.Errorf("want the decision written, got %v", got)
	}
}

func TestWriteResults_shouldWriteTheSecondaryResultsToTheirOwnFile(t *testing.T) {
	// setup
	rec := trialDir(t, "C")
	decision := map[string]any{"rho_plus": 1.0}

	// execute
	secErr, err := writeResults(rec, decision, func() (map[string]any, error) {
		return map[string]any{"kinds": map[string]int{"test_first": 2}}, nil
	})

	// assert
	if err != nil || secErr != nil {
		t.Fatalf("got %v, %v", secErr, err)
	}
	if _, ok := readJSON(t, filepath.Join(rec, "compliance.json"))["kinds"]; ok {
		t.Errorf("want the secondary results out of compliance.json")
	}
	if _, ok := readJSON(t, filepath.Join(rec, "compliance-secondary.json"))["kinds"]; !ok {
		t.Errorf("want the secondary results in compliance-secondary.json")
	}
}

func TestWriteResults_shouldRecordTheSecondaryErrorWithoutTheRecordPath(t *testing.T) {
	// setup: an earlier run left secondary results behind
	rec := trialDir(t, "T")
	if err := os.WriteFile(filepath.Join(rec, "compliance-secondary.json"), []byte(`{"kinds":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	secErr, _ := writeResults(rec, map[string]any{}, func() (map[string]any, error) {
		return nil, errors.New("git --git-dir " + rec + "/harness/snap.git: exit status 128")
	})

	// assert
	got := readJSON(t, filepath.Join(rec, "compliance-secondary.json"))
	msg, _ := got["error"].(string)
	if _, stale := got["kinds"]; stale || !strings.Contains(msg, "<record>") || strings.Contains(msg, "/T") {
		t.Errorf("want only the scrubbed error, got %v", got)
	}
	if strings.Contains(secErr.Error(), "/T") {
		t.Errorf("want the returned error scrubbed, got %q", secErr)
	}
}

func TestSecondaryNotes_shouldNameThePairOnlyAndSortTheErrors(t *testing.T) {
	// setup: both trials of a pair failed; the order of the lines must not
	// show which trial ran first (blinding, G42).
	recT, recC := "runs/pair4/attempt1/T", "runs/pair4/attempt1/C"
	errs := map[string]error{recT: errors.New("z failed in " + recT), recC: errors.New("a failed in " + recC)}

	// execute
	got := secondaryNotes([]string{recT, recC}, errs)

	// assert
	if len(got) != 2 || !strings.Contains(got[0], "a failed") || !strings.Contains(got[1], "z failed") {
		t.Fatalf("want two sorted lines, got %q", got)
	}
	for _, l := range got {
		if strings.Contains(l, "/T") || strings.Contains(l, "/C") || !strings.Contains(l, "pair 4 attempt1") {
			t.Errorf("got %q", l)
		}
	}
}

func TestBreakdown_shouldGiveTheRatesOfRequestsAndCounterexamplesApart(t *testing.T) {
	// setup: a test-first request and a not-test-first counterexample event
	ce := []protocol.Counterexample{{Input: "x"}}
	events := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 1, Stage: 1, CEs: ce}, {Turn: 2, Stage: 2}}
	js := []compliance.Judgment{{Class: compliance.TestFirst}, {Class: compliance.NotTestFirst}, {Class: compliance.NoImplementation}}

	// execute
	got := breakdown(events, js, nil, 3, 3)

	// assert: the request at stage 2 has no point and leaves its rate as it is
	if got.ByKind.Request.Judged != 1 || *got.ByKind.Request.RhoMinus != 1 || got.ByKind.Request.NoImplementation != 1 {
		t.Errorf("request: %+v", got.ByKind.Request)
	}
	if got.ByKind.Counterexample.Judged != 1 || *got.ByKind.Counterexample.RhoPlus != 0 {
		t.Errorf("counterexample: %+v", got.ByKind.Counterexample)
	}
}

func TestBreakdown_shouldLeaveTheRateOfAKindWithoutJudgedEventsNull(t *testing.T) {
	// setup: requests only
	events := []compliance.Event{{Turn: 0, Stage: 1}}
	js := []compliance.Judgment{{Class: compliance.TestFirst}}

	// execute
	got := breakdown(events, js, nil, 1, 1)

	// assert
	if got.ByKind.Counterexample.RhoPlus != nil || got.ByKind.Counterexample.RhoMinus != nil || got.ByKind.Request.RhoPlus == nil {
		t.Errorf("got %+v", got.ByKind)
	}
}

func TestTestFirstWindows_shouldListTheCommitsOfTheWindowOfEachTestFirstEvent(t *testing.T) {
	// setup: event 0 test-first with a window of b and c; event 1 deemed
	// (an empty window); event 2 not test-first
	turns := []compliance.Turn{{Stage: 1}, {Stage: 1}, {Stage: 2}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 0}, {Commit: "c", Turn: 1}, {Commit: "d", Turn: 1}, {Commit: "e", Turn: 2}}
	events := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 1, Stage: 1}, {Turn: 2, Stage: 2}}
	js := []compliance.Judgment{{Class: compliance.TestFirst, Window: 2}, {Class: compliance.DeemedTestFirst}, {Class: compliance.NotTestFirst, Window: 0}}

	// execute
	got := testFirstWindows(turns, ordered, events, js)

	// assert
	if len(got) != 1 || !slices.Equal(got[0], []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
}

func TestGranularityResult_shouldCarryTheWholeTestRuns(t *testing.T) {
	// execute
	got := granularityResult(compliance.Granularity{TestRuns: 3, WholeTestRuns: 2})

	// assert
	if got.TestRuns != 3 || got.WholeTestRuns != 2 {
		t.Errorf("got %+v", got)
	}
}
