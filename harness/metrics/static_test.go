package metrics_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

// Validates static.mjs against fixtures whose metrics were counted by hand.
func TestRunStatic_shouldMatchHandCountedFixtures(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	script, _ := filepath.Abs("static.mjs")

	// execute
	got, err := metrics.RunStatic("tdd-expt-agent:latest", script, []string{"testdata/basic", "testdata/dup"})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	basic := got[0]
	if len(basic.Files) != 3 {
		t.Fatalf("want 3 body files (index, lex, types; not unused or test), got %+v", basic.Files)
	}
	v := metrics.StaticValues(basic)
	want := metrics.Values{SLOC: 24, McCabeSum: 9, McCabeMean: 4.5, McCabeMax: 5, RegexCount: 2, RegexChars: 24, RegexOperators: 4, TypeEscapes: 4, PropagationCost: 5.0 / 9}
	if v.SLOC != want.SLOC || v.McCabeSum != want.McCabeSum || v.McCabeMean != want.McCabeMean || v.McCabeMax != want.McCabeMax ||
		v.RegexCount != want.RegexCount || v.RegexChars != want.RegexChars || v.RegexOperators != want.RegexOperators ||
		v.TypeEscapes != want.TypeEscapes || v.PropagationCost != want.PropagationCost {
		t.Errorf("want %+v, got %+v", want, v)
	}
	dup := got[1].Duplication
	if dup.Tokens == 0 || dup.DuplicatedTokens < 2*50 {
		t.Errorf("want the two identical bodies (more than 50 tokens each) duplicated, got %+v", dup)
	}
}

// Assumption G5: a pattern assembled from a template literal or a
// concatenation counts its characters and operators (the audit's loophole).
func TestRunStatic_shouldCountAssembledRegexPatterns(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	script, _ := filepath.Abs("static.mjs")

	// execute
	got, err := metrics.RunStatic("tdd-expt-agent:latest", script, []string{"testdata/regex"})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	v := metrics.StaticValues(got[0])
	if v.RegexCount != 5 || v.RegexChars != 36 || v.RegexOperators != 5 {
		t.Errorf("want 5 regexes, 36 chars, 5 operators, got %v, %v, %v", v.RegexCount, v.RegexChars, v.RegexOperators)
	}
	if v.RegexStructural != 2 || v.RegexMaxChars != 19 {
		t.Errorf("want 2 structural regexes (PATH and EITHER) and the longest of 19 chars, got %v and %v", v.RegexStructural, v.RegexMaxChars)
	}
}

// The three ways of writing the parser of the design-metrics audit
// (testdata/styles, stages 1 to 10): R is recursive descent with a function
// per syntax element, X reads the input with regular expressions after
// reducing the innermost brackets, A adds branches to one parse function.
// The values at stage 10 were checked by hand against the code.
func TestTrial_shouldTellTheAuditsThreeStylesApart(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	script, _ := filepath.Abs("static.mjs")
	want := map[string]metrics.Values{
		"R": {McCabeMax: 7, McCabeSum: 43, NamedFunctions: 19, MutualRecursionMax: 9, SelfRecursion: 0, RegexStructural: 0, RegexMaxChars: 10},
		"X": {McCabeMax: 8, McCabeSum: 25, NamedFunctions: 5, MutualRecursionMax: 0, SelfRecursion: 0, RegexStructural: 7, RegexMaxChars: 127},
		"A": {McCabeMax: 51, McCabeSum: 57, NamedFunctions: 1, MutualRecursionMax: 0, SelfRecursion: 1, RegexStructural: 3, RegexMaxChars: 18},
	}
	for _, style := range []string{"R", "X", "A"} {
		t.Run(style, func(t *testing.T) {
			// execute
			rows, err := metrics.Trial(filepath.Join("testdata", "styles", style), "tdd-expt-agent:latest", script)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 10 {
				t.Fatalf("want 10 stages, got %d", len(rows))
			}
			if !math.IsNaN(rows[9].ReworkWithin) || !math.IsNaN(rows[9].BranchSwitches) {
				t.Errorf("want NaN without a snapshot repository, got %v, %v", rows[9].ReworkWithin, rows[9].BranchSwitches)
			}
			got, w := rows[9].Values, want[style]
			if got.McCabeMax != w.McCabeMax || got.McCabeSum != w.McCabeSum || got.McCabeMaxShare != w.McCabeMax/w.McCabeSum ||
				got.NamedFunctions != w.NamedFunctions || got.MutualRecursionMax != w.MutualRecursionMax || got.SelfRecursion != w.SelfRecursion ||
				got.RegexStructural != w.RegexStructural || got.RegexMaxChars != w.RegexMaxChars {
				t.Errorf("stage 10: want %+v, got %+v", w, got)
			}
			// The change metrics agree with the audit's own script (the share of
			// touched functions counts the anonymous functions of a file as one).
			change := map[string][4]float64{ // touched share at 10, lines in new functions at 7 and 9, rises at 10
				"R": {1.0 / 20, 19.0 / 20, 7.0 / 9, 7}, "X": {1.0 / 6, 0.75, 0, 8}, "A": {0.5, 0, 0, 51},
			}[style]
			near := func(a, b float64) bool { return math.Abs(a-b) < 1e-12 } // false for NaN
			if !near(got.TouchedFunctionShare, change[0]) || !near(rows[6].NewFunctionLines, change[1]) ||
				!near(rows[8].NewFunctionLines, change[2]) || got.McCabeMaxGrowthPos != change[3] || !math.IsNaN(rows[0].NewFunctionLines) {
				t.Errorf("want %v, got %v, %v, %v, %v", change, got.TouchedFunctionShare, rows[6].NewFunctionLines, rows[8].NewFunctionLines, got.McCabeMaxGrowthPos)
			}
		})
	}
}

// Assumption G4 as DR-108 revised it: the decision points of ESLint's
// complexity rule (classic), with optional chains and the defaults of
// parameters and destructuring, counted by hand per function.
func TestRunStatic_shouldCountDecisionsLikeESLintComplexity(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	script, _ := filepath.Abs("static.mjs")

	// execute
	got, err := metrics.RunStatic("tdd-expt-agent:latest", script, []string{"testdata/mccabe"})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"chains": 4, "defaults": 3, "destructure": 5, "classic": 14, "plain": 1}
	seen := map[string]int{}
	for _, f := range got[0].Files {
		for _, fn := range f.Functions {
			seen[fn.Name] = fn.McCabe
		}
	}
	for name, w := range want {
		if seen[name] != w {
			t.Errorf("%s: want %d, got %d", name, w, seen[name])
		}
	}
}

// The lines after a template string or a regular expression with a quote
// must not be taken as part of a string (G165).
func TestRunStatic_shouldCountLinesAfterTemplatesAndRegexes(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	script, _ := filepath.Abs("static.mjs")

	// execute
	got, err := metrics.RunStatic("tdd-expt-agent:latest", script, []string{"testdata/tokens"})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if v := metrics.StaticValues(got[0]); v.SLOC != 5 {
		t.Errorf("want 5 code lines, got %v", v.SLOC)
	}
}
