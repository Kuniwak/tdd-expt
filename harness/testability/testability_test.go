package testability_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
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
	testCases := map[string]replay.Framework{"node": replay.NodeTest, "vitest": replay.Vitest, "vitest-threads": replay.Vitest}

	for fixture, f := range testCases {
		t.Run(fixture, func(t *testing.T) {
			tree := filepath.Join("testdata", fixture)

			// execute and assert: 3 ifs give 6 branches; the long-input
			// branch is never taken.
			covered, total, ok, err := m.Coverage(tree, body, f)
			if err != nil || !ok || covered != 5 || total != 6 {
				t.Errorf("coverage: want 5 of 6, got %d of %d (%v)", covered, total, err)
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
