package main

import (
	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// kinds counts the events of each kind (DR-106 metric 4, assumption G63).
type kinds struct {
	TestFirst        int `json:"test_first"`
	Deemed           int `json:"deemed"`
	TestLast         int `json:"test_last"`
	NoTest           int `json:"no_test"`
	NoImplementation int `json:"no_implementation"`
}

// rates are the kinds of some events with rho+ and rho- over the judged
// ones (null without a judged event).
type rates struct {
	kinds
	Judged   int      `json:"judged"`
	RhoPlus  *float64 `json:"rho_plus"`
	RhoMinus *float64 `json:"rho_minus"`
}

type stageRates struct {
	Stage int `json:"stage"`
	rates
}

// compaction compares the events before and after the first automatic
// compaction (DR-106 metric 5). Consistent is false when the transcript's
// turns do not match turns.jsonl; Before and After are then null. After is
// null without a compaction.
type compaction struct {
	Turns      []int  `json:"turns"`
	Consistent bool   `json:"consistent"`
	Before     *rates `json:"before"`
	After      *rates `json:"after"`
}

// byKind gives the request events and the counterexample events apart
// (formal-plan.md 2.6); a kind without judged events has null rates.
type byKind struct {
	Request        rates `json:"request"`
	Counterexample rates `json:"counterexample"`
}

type breakdownResult struct {
	Kinds      kinds        `json:"kinds"`
	ByStage    []stageRates `json:"by_stage"`
	ByKind     byKind       `json:"by_kind"`
	Compaction compaction   `json:"compaction"`
}

func kindsOf(t compliance.Tally) kinds {
	return kinds{t.TestFirst, t.Deemed, t.TestLast, t.NoTest, t.NoImplementation}
}

func ratesOf(t compliance.Tally) rates {
	r := rates{kinds: kindsOf(t), Judged: t.Judged()}
	if plus, minus, ok := t.Rates(); ok {
		r.RhoPlus, r.RhoMinus = &plus, &minus
	}
	return r
}

// breakdown is the part of compliance.json for metrics 4 and 5. compactions
// are the turns of the automatic compactions, inits the turns the
// transcript starts, and turns the entries of turns.jsonl.
func breakdown(events []compliance.Event, js []compliance.Judgment, compactions []int, inits, turns int) breakdownResult {
	out := breakdownResult{Kinds: kindsOf(compliance.TallyOf(js)), ByStage: []stageRates{}}
	for _, s := range compliance.ByStage(events, js) {
		out.ByStage = append(out.ByStage, stageRates{Stage: s.Stage, rates: ratesOf(s.Tally)})
	}
	req, cex := compliance.ByKind(events, js)
	out.ByKind = byKind{Request: ratesOf(req), Counterexample: ratesOf(cex)}
	out.Compaction = compaction{Turns: append([]int{}, compactions...), Consistent: inits == turns}
	switch {
	case !out.Compaction.Consistent:
	case len(compactions) == 0:
		all := ratesOf(compliance.TallyOf(js))
		out.Compaction.Before = &all
	default:
		before, after := compliance.AroundCompaction(events, js, compactions[0])
		b, a := ratesOf(before), ratesOf(after)
		out.Compaction.Before, out.Compaction.After = &b, &a
	}
	return out
}

// testFirstWindows returns, for each test-first event, the commits of the
// snapshots in its window, for cmd/replay to look for a failing test there
// (formal-plan.md 2.6, assumption G87).
func testFirstWindows(turns []compliance.Turn, ordered []compliance.Snapshot, events []compliance.Event, js []compliance.Judgment) [][]string {
	out := [][]string{}
	for i, e := range events {
		if js[i].Class != compliance.TestFirst {
			continue
		}
		w := []string{}
		for _, s := range compliance.After(turns, ordered, e)[:js[i].Window] {
			w = append(w, s.Commit)
		}
		out = append(out, w)
	}
	return out
}

// afterPoint names the split of a not-test-first event (metric 4).
func afterPoint(j compliance.Judgment) string {
	switch {
	case j.Class != compliance.NotTestFirst:
		return ""
	case j.TestLast:
		return "test-last"
	}
	return "no-test"
}

// unionInputs joins two lists of inputs, keeping the first of each key.
func unionInputs(a, b []input) []input {
	seen := map[string]bool{}
	var out []input
	for _, in := range append(append([]input{}, a...), b...) {
		if !seen[in.key()] {
			seen[in.key()] = true
			out = append(out, in)
		}
	}
	return out
}

// granularity is DR-106 metric 6 (assumption G63).
type granularity struct {
	TestRuns int `json:"test_runs"`
	// WholeTestRuns are the test runs that ran every test (formal-plan.md
	// 2.6, G87).
	WholeTestRuns int      `json:"whole_test_runs"`
	CheckRuns     int      `json:"check_runs"`
	Episodes      int      `json:"episodes"`
	Unverified    int      `json:"unverified_edits"`
	Median        *float64 `json:"median_edits"`
	SD            *float64 `json:"sd_edits"`
}

func granularityResult(g compliance.Granularity) granularity {
	return granularity{g.TestRuns, g.WholeTestRuns, g.CheckRuns, g.Episodes, g.Unverified, g.Median, g.SD}
}

// refactoring is DR-106 metric 7 (assumption G63).
type refactoringCount struct {
	BodyEdits  int      `json:"body_edits"`
	Judged     int      `json:"judged"`
	Preserving int      `json:"preserving"`
	Share      *float64 `json:"share"`
}

type stageRefactoring struct {
	Stage int `json:"stage"`
	refactoringCount
}

type refactoring struct {
	refactoringCount
	ByStage []stageRefactoring `json:"by_stage"`
}

func countOf(r compliance.Refactoring) refactoringCount {
	c := refactoringCount{BodyEdits: r.BodyEdits, Judged: r.Judged, Preserving: r.Preserving}
	if s, ok := r.Share(); ok {
		c.Share = &s
	}
	return c
}

func refactoringResult(total compliance.Refactoring, stages []compliance.StageRefactoring) refactoring {
	out := refactoring{refactoringCount: countOf(total), ByStage: []stageRefactoring{}}
	for _, s := range stages {
		out.ByStage = append(out.ByStage, stageRefactoring{Stage: s.Stage, refactoringCount: countOf(s.Refactoring)})
	}
	return out
}
