package testability_test

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

func TestBranches_shouldMergeRunsOntoTheBaseline(t *testing.T) {
	// setup: two files; b.ts never loaded
	base := map[string]testability.FileCoverage{"a.ts": {B: map[string][]int{"0": {0, 0}, "1": {0, 0}}}, "b.ts": {B: map[string][]int{"0": {0, 0}}}}
	runs := []map[string]testability.FileCoverage{{"a.ts": {B: map[string][]int{"0": {1, 0}}}}, {"a.ts": {B: map[string][]int{"0": {0, 2}, "1": {0, 1}}}}}

	// execute
	covered, total := testability.Branches(base, runs)

	// assert
	if covered != 3 || total != 6 {
		t.Errorf("want 3 of 6, got %d of %d", covered, total)
	}
}

func TestBranches_shouldCountOnlyPathsTakenAtLeastOnce(t *testing.T) {
	base := map[string]testability.FileCoverage{"x.ts": {B: map[string][]int{"0": {0, 0, 0}}}}
	runs := []map[string]testability.FileCoverage{{"x.ts": {B: map[string][]int{"0": {5, 0, 0}}}}}
	if covered, total := testability.Branches(base, runs); covered != 1 || total != 3 {
		t.Errorf("want 1 of 3, got %d of %d", covered, total)
	}
}

func TestStatements_shouldMergeRunsOntoTheBaseline(t *testing.T) {
	// setup: a.ts has 3 statements, b.ts (never loaded) 2
	base := map[string]testability.FileCoverage{"a.ts": {S: map[string]int{"0": 0, "1": 0, "2": 0}}, "b.ts": {S: map[string]int{"0": 0, "1": 0}}}
	runs := []map[string]testability.FileCoverage{{"a.ts": {S: map[string]int{"0": 1, "1": 0}}}, {"a.ts": {S: map[string]int{"1": 0, "2": 4}}}}

	// execute
	covered, total := testability.Statements(base, runs)

	// assert
	if covered != 2 || total != 5 {
		t.Errorf("want 2 of 5, got %d of %d", covered, total)
	}
}

func TestQuality_shouldCountOnlyDecidedCalls(t *testing.T) {
	// setup: every oracle accepts; "abc" is generated (use {1}), "" is not.
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	jsdoc := "jsdoc"
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: "x", NArgs: 1, Accepted: false},
		{Input: "", NArgs: 1, Accepted: false},
		{Input: "abc", NArgs: 2, Mode: &jsdoc, Accepted: true}, // a mode before stage 42: not decided
		{Input: "abc", NArgs: 2, Accepted: true},               // a second argument that is not a mode
	}

	// execute
	agreed, judged, err := testability.Quality(calls, 1, asks)

	// assert
	if err != nil || agreed != 1 || judged != 2 {
		t.Errorf("want 1 of 2, got %d of %d (%v)", agreed, judged, err)
	}
}

func TestQuality_shouldCountAgreementsOnBothSidesAndModesFromTheModeStage(t *testing.T) {
	// setup: every oracle accepts, so generated inputs are to accept.
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	jsdoc := "jsdoc"
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},               // agrees
		{Input: "x", NArgs: 1, Accepted: false},                // disagrees
		{Input: "y", NArgs: 1, Accepted: true},                 // agrees
		{Input: "abc", NArgs: 2, Mode: &jsdoc, Accepted: true}, // a mode at stage 42: decided, agrees
	}

	// execute
	agreed, judged, err := testability.Quality(calls, 42, asks)

	// assert
	if err != nil || agreed != 3 || judged != 4 {
		t.Errorf("want 3 of 4, got %d of %d (%v)", agreed, judged, err)
	}
}

// Validates the measurements on fixtures with known coverage, calls and
// fragility, in both supported frameworks.
func TestMeasurer_shouldMeasureKnownFixtures(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts containers")
	}
	tr, err := env.UpImage(env.LocalDocker, "tdd-expt-metrics:latest", []string{"api.anthropic.com"}, []string{"registry.npmjs.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Down()
	reporters, _ := filepath.Abs("../replay/reporters")
	m := testability.Measurer{Runner: replay.Runner{Trial: tr, ReportersDir: reporters, Timeout: 120 * time.Second}}
	if err := m.Prepare(); err != nil {
		t.Fatal(err)
	}
	body := []string{"src/index.ts"}
	testCases := map[string]replay.Framework{"node": replay.NodeTest, "vitest": replay.Vitest, "vitest-threads": replay.Vitest, "node-tsc": replay.NodeTest, "vitest2": replay.Vitest, "node-build": replay.NodeTest}

	for fixture, f := range testCases {
		t.Run(fixture, func(t *testing.T) {
			tree := filepath.Join("testdata", fixture)

			// execute and assert: 3 ifs give 6 branches; the long-input
			// branch is never taken.
			covered, total, ok, err := m.Coverage(tree, body, f)
			if err != nil || !ok || covered != 5 || total != 6 {
				t.Errorf("coverage: want 5 of 6, got %d of %d (%v)", covered, total, err)
			}
			// 7 statements; the throw of the long input never runs.
			all, err := m.CoverageAll(tree, body, f)
			if err != nil || !all.Observed || all.StatementsCovered != 6 || all.StatementsTotal != 7 || all.BranchesCovered != 5 {
				t.Errorf("statements: want 6 of 7, got %+v (%v)", all, err)
			}

			// The whole suite at once: every call, and the third test fails.
			suite, events, err := m.SuiteCalls(tree, f)
			if err != nil || len(suite) != 3 || len(events) != 3 {
				t.Errorf("suite calls: want 3 calls and 3 tests, got %+v, %+v (%v)", suite, events, err)
			}
			failed := 0
			for _, e := range events {
				if !e.Passed {
					failed++
				}
			}
			if failed != 1 {
				t.Errorf("suite calls: want one failed test, got %+v", events)
			}

			calls, err := m.Calls(tree, f)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{"abc": true, "": false}
			if len(calls) != len(want) {
				t.Errorf("calls: want %v, got %+v", want, calls)
			}
			for _, c := range calls {
				if acc, ok := want[c.Input]; !ok || acc != c.Accepted {
					t.Errorf("calls: unexpected %+v", c)
				}
			}

			// One passing test at a time: "abc" takes the false sides of the
			// first two ifs and the true side of the third (3 of 6
			// branches, 4 of 7 statements); "" takes the first if's true
			// side (1 of 6, 2 of 7). The failing test is left out.
			per, err := m.PerTestCoverage(tree, body, f)
			if err != nil {
				t.Fatal(err)
			}
			wantPer := map[string][4]int{"accepts a name": {3, 6, 4, 7}, "rejects empty": {1, 6, 2, 7}}
			if len(per) != len(wantPer) {
				t.Errorf("per-test coverage: want %v, got %+v", wantPer, per)
			}
			for _, c := range per {
				if w, ok := wantPer[c.Name]; !ok || w != [4]int{c.BranchesCovered, c.BranchesTotal, c.StatementsCovered, c.StatementsTotal} {
					t.Errorf("per-test coverage: unexpected %+v", c)
				}
			}

			broken, passing, err := m.Fragility(tree, body, "testdata/next", body, f, t.TempDir())
			if err != nil || broken != 1 || passing != 2 {
				t.Errorf("fragility: want 1 of 2, got %d of %d (%v)", broken, passing, err)
			}
			if r := testability.Ratio(broken, passing); math.Abs(r-0.5) > 1e-12 {
				t.Errorf("ratio: got %v", r)
			}
		})
	}
}

func TestPrepare_shouldKeepOnlyTheBodyAndInstallFiles(t *testing.T) {
	// setup
	src := t.TempDir()
	for _, f := range []string{"CLAUDE.md", "src/index.ts", "src/lex.ts", "src/unused.ts", "test/a.test.ts", "vitest.config.ts", "package.json", "package-lock.json", "tsconfig.json", "tsconfig.test.json", "NOTES.md", "node_modules/x/index.js"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(src, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(t.TempDir(), "out")

	// execute
	err := testability.Prepare(src, []string{"src/index.ts", "src/lex.ts"}, dst)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	_ = filepath.WalkDir(dst, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			rel, _ := filepath.Rel(dst, p)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	})
	want := []string{"package-lock.json", "package.json", "src/index.ts", "src/lex.ts", "tsconfig.json", "tsconfig.test.json"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("want %v, got %v", want, got)
	}
}

// G8 as DR-108 revised it: one measurement may spend 20 dollars and 8 hours.
func TestBudget_shouldBeTheLargeLimitsOfDR108(t *testing.T) {
	if testability.BudgetUSD != "20" || testability.MaxWall != 8*time.Hour {
		t.Errorf("want 20 dollars and 8 hours, got %s and %v", testability.BudgetUSD, testability.MaxWall)
	}
}

func TestLimitHit_shouldNameTheLimitThatStoppedTheAgent(t *testing.T) {
	cases := []struct {
		subtype string
		stopped bool
		want    string
	}{
		{"success", false, ""},
		{"error_max_budget_usd", false, "budget"},
		{"", true, "wall"},
		{"error_during_execution", false, ""},
	}
	for _, c := range cases {
		// execute
		got := testability.LimitHit(c.subtype, c.stopped)

		// assert
		if got != c.want {
			t.Errorf("%q, %v: want %q, got %q", c.subtype, c.stopped, c.want, got)
		}
	}
}

func TestQualitySkipping_shouldLeaveOutACallTheOraclesFailOn(t *testing.T) {
	// setup: every oracle accepts, but one fails on "bad" (DR-128: a
	// precondition violation, which allows any behavior)
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	ok := asks[3]
	asks[3] = func(in string) (bool, error) {
		if in == "bad" {
			return false, errors.New("RangeError: Maximum call stack size exceeded")
		}
		return ok(in)
	}
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: "bad", NArgs: 1, Accepted: false},
	}

	// execute
	agreed, judged, skipped, err := testability.QualitySkipping(stage.Full, calls, 1, asks)
	_, _, strictErr := testability.QualityIn(stage.Full, calls, 1, asks)

	// assert: the primary rule still fails (G118)
	if err != nil || agreed != 1 || judged != 1 || skipped != 1 {
		t.Errorf("want 1 of 1 and 1 skipped, got %d of %d, %d skipped (%v)", agreed, judged, skipped, err)
	}
	if strictErr == nil {
		t.Error("want the primary rule to fail on the oracle's failure")
	}
}

func TestQualitySkippingEach_shouldCountTheCallsTheRecognizerAndTheOraclesLeaveOutApart(t *testing.T) {
	// setup: one input the recognizer does not decide in time and one the
	// oracles fail on (the subject's own tests, DR-141 and DR-143)
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	ok := asks[0]
	asks[0] = func(in string) (bool, error) {
		if in == "bad" {
			return false, errors.New("oracle: no answer within 30s")
		}
		return ok(in)
	}
	limit := testability.RecognizeLimit
	testability.RecognizeLimit = 200 * time.Millisecond
	defer func() { testability.RecognizeLimit = limit }()
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: "bad", NArgs: 1, Accepted: false},
		{Input: strings.Repeat("?", 30000) + "T", NArgs: 1, Accepted: false},
		{Input: "def", NArgs: 1, Accepted: false},
	}

	// execute
	agreed, judged, unrecognized, unanswered, err := testability.QualitySkippingEach(stage.Full, calls, 1, asks, testability.NewRecognitions())

	// assert
	if err != nil || agreed != 1 || judged != 2 || unrecognized != 1 || unanswered != 1 {
		t.Errorf("want 1 of 2, 1 unrecognized and 1 unanswered, got %d of %d, %d and %d (%v)", agreed, judged, unrecognized, unanswered, err)
	}
}

func TestQualitySkippingEach_shouldSearchAnInputOnceAcrossStages(t *testing.T) {
	// setup: an input the recognizer does not decide in time recurs at the
	// next stage (G161)
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	limit := testability.RecognizeLimit
	testability.RecognizeLimit = 300 * time.Millisecond
	defer func() { testability.RecognizeLimit = limit }()
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: strings.Repeat("?", 30000) + "T", NArgs: 1, Accepted: false},
	}
	memo := testability.NewRecognitions()
	_, _, _, _, _ = testability.QualitySkippingEach(stage.Full, calls, 1, asks, memo)

	// execute
	start := time.Now()
	agreed, judged, unrecognized, unanswered, err := testability.QualitySkippingEach(stage.Full, calls, 2, asks, memo)
	took := time.Since(start)

	// assert
	if err != nil || agreed != 1 || judged != 1 || unrecognized != 1 || unanswered != 0 {
		t.Errorf("want 1 of 1 and 1 unrecognized, got %d of %d, %d and %d (%v)", agreed, judged, unrecognized, unanswered, err)
	}
	if took >= 150*time.Millisecond {
		t.Errorf("want the second stage not to search again, took %v", took)
	}
}

func TestRecognitions_shouldCountSearchedTimedOutAndReusedInputs(t *testing.T) {
	// setup
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	limit := testability.RecognizeLimit
	testability.RecognizeLimit = 200 * time.Millisecond
	defer func() { testability.RecognizeLimit = limit }()
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: strings.Repeat("?", 30000) + "T", NArgs: 1, Accepted: false},
	}
	memo := testability.NewRecognitions()

	// execute
	_, _, _, _, _ = testability.QualitySkippingEach(stage.Full, calls, 1, asks, memo)
	_, _, _, _, _ = testability.QualitySkippingEach(stage.Full, calls, 2, asks, memo)

	// assert
	if searched, timedOut, reused := memo.Counts(); searched != 2 || timedOut != 1 || reused != 2 {
		t.Errorf("want 2 searched, 1 timed out, 2 reused, got %d, %d, %d", searched, timedOut, reused)
	}
}

func TestQualitySkippingEach_shouldJudgeAnInputEveryOracleRejectsWithoutTheRecognizer(t *testing.T) {
	// setup: every oracle rejects, so the requirement is reject whatever the
	// recognizer would say (DR-144); the input is one it does not decide in
	// time
	asks := oracle.Fixed(requirement.Verdicts{false, false, false, false})
	limit := testability.RecognizeLimit
	testability.RecognizeLimit = 200 * time.Millisecond
	defer func() { testability.RecognizeLimit = limit }()
	calls := []testability.Call{
		{Input: strings.Repeat("?", 30000) + "T", NArgs: 1, Accepted: false},
	}
	memo := testability.NewRecognitions()

	// execute
	agreed, judged, unrecognized, unanswered, err := testability.QualitySkippingEach(stage.Full, calls, 1, asks, memo)

	// assert
	if err != nil || agreed != 1 || judged != 1 || unrecognized != 0 || unanswered != 0 {
		t.Errorf("want 1 of 1 and none left out, got %d of %d, %d and %d (%v)", agreed, judged, unrecognized, unanswered, err)
	}
	if searched, _, _ := memo.Counts(); searched != 0 {
		t.Errorf("want the recognizer not to search, searched %d", searched)
	}
}

func TestQualitySkipping_shouldLeaveOutACallTheRecognizerCannotDecideInTime(t *testing.T) {
	// setup: the requirement of an input the recognizer does not finish in
	// time is not decided either (DR-128, addendum)
	asks := oracle.Fixed(requirement.Verdicts{true, true, true, true})
	limit := testability.RecognizeLimit
	testability.RecognizeLimit = 200 * time.Millisecond
	defer func() { testability.RecognizeLimit = limit }()
	calls := []testability.Call{
		{Input: "abc", NArgs: 1, Accepted: true},
		{Input: strings.Repeat("?", 30000) + "T", NArgs: 1, Accepted: false},
	}

	// execute
	agreed, judged, skipped, err := testability.QualitySkipping(stage.Full, calls, 1, asks)

	// assert
	if err != nil || agreed != 1 || judged != 1 || skipped != 1 {
		t.Errorf("want 1 of 1 and 1 skipped, got %d of %d, %d skipped (%v)", agreed, judged, skipped, err)
	}
}
