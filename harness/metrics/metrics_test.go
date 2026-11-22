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
	if !math.IsNaN(v.McCabeMean) || !math.IsNaN(v.McCabeMax) || !math.IsNaN(v.McCabeMaxShare) || !math.IsNaN(v.Duplication) {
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

func TestStaticValues_shouldReportTheLargestFunctionsShareAndNamedFunctions(t *testing.T) {
	// setup: parse (McCabe 6), two callbacks (1 each) and module code (2)
	fns := []metrics.Function{{Name: "<module>", McCabe: 2}, {Name: "parse", McCabe: 6}, {Name: "<anonymous>", McCabe: 1}, {Name: "<anonymous>", McCabe: 1}}

	// execute
	v := metrics.StaticValues(metrics.Static{Files: []metrics.File{file("a", fns)}})

	// assert
	if v.McCabeMaxShare != 0.6 {
		t.Errorf("max share: want 6/10, got %v", v.McCabeMaxShare)
	}
	if v.NamedFunctions != 1 {
		t.Errorf("named functions: want 1 (parse), got %v", v.NamedFunctions)
	}
}

func TestStaticValues_shouldSeparateMutualFromSelfRecursion(t *testing.T) {
	// setup: union -> postfix -> primary -> union is a cycle across two files,
	// and primary -> group -> union joins group to it; walk calls itself; the
	// callback's call is not a named function's; push and parse are unknown.
	fn := func(name string, calls ...string) metrics.Function {
		return metrics.Function{Name: name, McCabe: 1, Calls: calls}
	}
	a := file("a.ts", []metrics.Function{fn("union", "postfix", "push"), fn("postfix", "primary"), fn("group", "union")})
	b := file("b.ts", []metrics.Function{fn("primary", "union", "group"), fn("walk", "walk"), fn("<anonymous>", "parse")})

	// execute
	v := metrics.StaticValues(metrics.Static{Files: []metrics.File{a, b}})

	// assert
	if v.MutualRecursionMax != 4 {
		t.Errorf("largest mutual SCC: want 4 (union, postfix, primary, group), got %v", v.MutualRecursionMax)
	}
	if v.SelfRecursion != 1 {
		t.Errorf("self recursion: want 1 (walk), got %v", v.SelfRecursion)
	}
}

func TestStaticValues_shouldSumStructuralRegexesAndTakeTheLongest(t *testing.T) {
	// setup
	a, b := file("a.ts", nil), file("b.ts", nil)
	a.Regex.Structural, a.Regex.MaxChars = 2, 19
	b.Regex.Structural, b.Regex.MaxChars = 1, 30

	// execute
	v := metrics.StaticValues(metrics.Static{Files: []metrics.File{a, b}})

	// assert
	if v.RegexStructural != 3 || v.RegexMaxChars != 30 {
		t.Errorf("want 3 structural and longest 30, got %v and %v", v.RegexStructural, v.RegexMaxChars)
	}
}

func TestChangeValues_shouldMeasureTheShareOfTouchedFunctionsAndOfLinesInNewFunctions(t *testing.T) {
	// setup: g grows by lines 7-8 and the new h takes lines 9-12 (with a
	// callback at 10-11, which belongs to h); line 13 is outside functions.
	fn := func(name string, start, end int) metrics.Function {
		return metrics.Function{Name: name, Start: start, End: end}
	}
	old := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{fn("f", 1, 3), fn("g", 4, 6), fn("<anonymous>", 5, 5)})}}
	cur := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{fn("f", 1, 3), fn("g", 4, 8), fn("<anonymous>", 5, 5), fn("h", 9, 12), fn("<anonymous>", 10, 11)})}}
	changes := []metrics.Change{{Path: "a.ts", Added: []int{7, 8, 9, 10, 11, 12, 13}}}

	// execute
	got := metrics.ChangeValues(old, cur, map[string]int{"a.ts": 6}, changes, nil)

	// assert
	if got.TouchedFunctionShare != 3.0/4 {
		t.Errorf("touched share: want 3/4 (g, h and the anonymous functions of the keys f, g, h, anonymous), got %v", got.TouchedFunctionShare)
	}
	if !(math.Abs(got.NewFunctionLines-4.0/6) < 1e-12) {
		t.Errorf("lines in new functions: want 4/6, got %v", got.NewFunctionLines)
	}
}

func TestChangeValues_shouldGiveALineToTheInnermostNamedFunction(t *testing.T) {
	// setup: the new inner (7-9) is declared inside outer (1-10), which
	// existed; lines 7-9 belong to inner, line 3 to outer.
	fn := func(name string, start, end int) metrics.Function {
		return metrics.Function{Name: name, Start: start, End: end}
	}
	old := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{fn("outer", 1, 7)})}}
	for _, order := range [][]metrics.Function{{fn("outer", 1, 10), fn("inner", 7, 9)}, {fn("inner", 7, 9), fn("outer", 1, 10)}} {
		cur := metrics.Static{Files: []metrics.File{file("a.ts", order)}}

		// execute
		got := metrics.ChangeValues(old, cur, map[string]int{"a.ts": 7}, []metrics.Change{{Path: "a.ts", Added: []int{3, 7, 8, 9}}}, nil)

		// assert
		if got.NewFunctionLines != 0.75 {
			t.Errorf("want 3/4 for %v, got %v", order, got.NewFunctionLines)
		}
	}
}

func TestChangeValues_shouldLeaveTheShareOfLinesInNewFunctionsUndefinedWithoutLinesInFunctions(t *testing.T) {
	// setup
	old := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{{Name: "f", Start: 1, End: 3}})}}

	// execute
	got := metrics.ChangeValues(old, old, map[string]int{"a.ts": 5}, []metrics.Change{{Path: "a.ts", Added: []int{5}}}, nil)

	// assert
	if !math.IsNaN(got.NewFunctionLines) {
		t.Errorf("want NaN, got %v", got.NewFunctionLines)
	}
}

func TestChangeValues_shouldLeaveTheShareOfLinesInNewFunctionsUndefinedAtTheFirstStage(t *testing.T) {
	// setup
	cur := metrics.Static{Files: []metrics.File{file("a.ts", []metrics.Function{{Name: "f", Start: 1, End: 3}})}}

	// execute
	got := metrics.ChangeValues(metrics.Static{}, cur, nil, []metrics.Change{{Path: "a.ts", Added: []int{1, 2, 3}}}, nil)

	// assert
	if !math.IsNaN(got.NewFunctionLines) {
		t.Errorf("want NaN, got %v", got.NewFunctionLines)
	}
}

func TestGrowth_shouldTakeTheStepOfTheLargestFunctionAndSumItsRises(t *testing.T) {
	// setup: McCabeMax 3, 9, undefined (no functions, taken as 0), 5
	rows := []metrics.Row{{Stage: 1}, {Stage: 2}, {Stage: 3}, {Stage: 4}}
	for i, m := range []float64{3, 9, math.NaN(), 5} {
		rows[i].McCabeMax = m
	}

	// execute
	metrics.Growth(rows)

	// assert
	for i, w := range [][2]float64{{3, 3}, {6, 9}, {-9, 9}, {5, 14}} {
		if rows[i].McCabeMaxGrowth != w[0] || rows[i].McCabeMaxGrowthPos != w[1] {
			t.Errorf("stage %d: want step %v and rises %v, got %v and %v", i+1, w[0], w[1], rows[i].McCabeMaxGrowth, rows[i].McCabeMaxGrowthPos)
		}
	}
}

func TestGrowth_shouldPairTheGrowthOfTestUnitsWithThatOfNamedFunctions(t *testing.T) {
	// setup
	rows := []metrics.Row{{Stage: 1}, {Stage: 2}}
	rows[0].TestFiles, rows[0].TestSuites, rows[0].TestCases, rows[0].NamedFunctions = 1, 1, 3, 2
	rows[1].TestFiles, rows[1].TestSuites, rows[1].TestCases, rows[1].NamedFunctions = 1, 2, 7, 2

	// execute
	metrics.Growth(rows)

	// assert
	if g := rows[0]; g.TestFilesGrowth != 1 || g.TestSuitesGrowth != 1 || g.TestCasesGrowth != 3 || g.NamedFunctionsGrowth != 2 {
		t.Errorf("stage 1: want the stocks as growth from nothing, got %+v", g.Values)
	}
	if g := rows[1]; g.TestFilesGrowth != 0 || g.TestSuitesGrowth != 1 || g.TestCasesGrowth != 4 || g.NamedFunctionsGrowth != 0 {
		t.Errorf("stage 2: want 0, 1, 4 and 0, got %+v", g.Values)
	}
}
