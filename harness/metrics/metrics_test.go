package metrics_test

import (
	"math"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

func file(path string, fns []metrics.Function, imports ...string) metrics.File {
	return metrics.File{Path: path, Functions: fns, Imports: imports}
}

func TestPropagationCost_shouldBeTheDensityOfReachabilityIncludingSelf(t *testing.T) {
	// setup: a -> b -> c; reach: a{a,b,c} b{b,c} c{c} = 6 of 9
	files := []metrics.File{file("a", nil, "b"), file("b", nil, "c"), file("c", nil)}

	// execute
	got := metrics.PropagationCost(files)

	// assert
	if math.Abs(got-6.0/9) > 1e-12 {
		t.Errorf("want 6/9, got %v", got)
	}
}

func TestStaticValues_shouldBeUndefinedWithoutFunctionsOrTokens(t *testing.T) {
	// execute
	v := metrics.StaticValues(metrics.Static{Files: []metrics.File{file("a", nil)}})

	// assert
	if !math.IsNaN(v.McCabeMean) || !math.IsNaN(v.McCabeMax) || !math.IsNaN(v.Duplication) {
		t.Errorf("want NaN, got %+v", v)
	}
}

func TestChangeValues(t *testing.T) {
	// setup: the old body has a.ts (10 lines, f at 1-5, g at 6-10) and b.ts
	// (10 lines); the new body adds c.ts. Lines 2 and 3 of a.ts are removed
	// (in f) and a line is added at 8 (in g of the new version); b.ts is
	// unchanged; test.ts (not body) changes.
	f := metrics.Function{Name: "f", Start: 1, End: 5}
	g := metrics.Function{Name: "g", Start: 6, End: 10}
	h := metrics.Function{Name: "h", Start: 1, End: 3}
	old := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{f, g}, "b.ts"), file("b.ts", nil)}}
	cur := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{f, {Name: "g", Start: 4, End: 9}}, "b.ts", "c.ts"), file("b.ts", nil), file("c.ts", []metrics.Function{h})}}
	changes := []metrics.Change{
		{Path: "a.ts", Removed: []int{2, 3}, Added: []int{8}},
		{Path: "c.ts", Added: []int{1, 2, 3}},
		{Path: "test.ts", Added: []int{1}},
	}
	history := [][]string{{"a.ts", "c.ts"}}

	// execute
	got := metrics.ChangeValues(old, cur, map[string]int{"a.ts": 10, "b.ts": 10}, changes, history)
	files, fns, rework, co, touched := got.TouchedFiles, got.TouchedFunctions, got.Rework, got.CoChange, got.Touched

	// assert
	if files != 2 || len(touched) != 2 {
		t.Errorf("touched files: want 2, got %v %v", files, touched)
	}
	if fns != 3 {
		t.Errorf("touched functions: want 3 (f, g, h), got %v", fns)
	}
	if rework != 2.0/20 {
		t.Errorf("rework: want 2/20, got %v", rework)
	}
	if math.Abs(co-1.0/3) > 1e-12 {
		t.Errorf("co-change: want 1/3 (a-c of 3 pairs), got %v", co)
	}
}
