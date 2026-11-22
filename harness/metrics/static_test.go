package metrics_test

import (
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
}
