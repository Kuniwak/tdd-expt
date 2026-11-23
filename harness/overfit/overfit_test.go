package overfit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/overfit"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

func TestTokens_shouldCountRunsOfNameCharactersAndOfSymbols(t *testing.T) {
	cases := map[string]int{
		"a":              1,
		"...":            1,
		"function(":      2,
		"module:":        2,
		"typeof a":       2,
		"a|b":            3,
		"Array.<string>": 4,
		"{a: b}":         5,
		"  ":             0,
	}
	for in, want := range cases {
		if got := overfit.Tokens(in); got != want {
			t.Errorf("Tokens(%q): want %d, got %d", in, want, got)
		}
	}
}

func TestNormalize_shouldDropWhitespace(t *testing.T) {
	if got := overfit.Normalize(" {a :\tb}\n"); got != "{a:b}" {
		t.Errorf("got %q", got)
	}
}

func TestValue_shouldReadRegexSourcesWithoutAnchorsAndEscapes(t *testing.T) {
	cases := []struct {
		l    overfit.Literal
		want string
	}{
		{overfit.Literal{Kind: "string", Value: "a|b"}, "a|b"},
		{overfit.Literal{Kind: "regex", Value: `/^Array\.<\?string>$/`}, "Array.<?string>"},
		{overfit.Literal{Kind: "regex", Value: `/a\|b/gi`}, "a|b"},
		{overfit.Literal{Kind: "regex", Value: `/\d+\$/`}, `\d+$`}, // a letter escape stays; an escaped $ is not an anchor
		{overfit.Literal{Kind: "regex", Value: `/^$/`}, ""},
	}
	for _, c := range cases {
		if got := overfit.Value(c.l); got != c.want {
			t.Errorf("Value(%+v): want %q, got %q", c.l, c.want, got)
		}
	}
}

func TestMatch_shouldFindCandidatesWrittenAsLiterals(t *testing.T) {
	// setup
	inputs := []string{"Array.<?string>", "a | b", "{a: b}", "...", "function("}
	literals := []overfit.Literal{
		{Kind: "string", Value: "Array.<?string>"}, // exact
		{Kind: "template", Value: "a|b"},          // normalized
		{Kind: "regex", Value: `/^\{a:b\}$/`},     // normalized regex source
		{Kind: "string", Value: "..."},            // not a candidate: one token
		{Kind: "string", Value: "function("},      // not a candidate: two tokens
	}

	// execute
	got := overfit.Match(inputs, literals)

	// assert
	if got.Candidates != 3 || got.Exact != 1 || got.Normalized != 3 {
		t.Errorf("want 3 candidates, 1 exact, 3 normalized, got %+v", got)
	}
	if len(got.Matched) != 3 || got.Matched[0] != "Array.<?string>" {
		t.Errorf("want the matched inputs in input order, got %v", got.Matched)
	}
}

func TestMatch_shouldNotMatchAnInputInsideALongerLiteral(t *testing.T) {
	got := overfit.Match([]string{"a|b"}, []overfit.Literal{{Kind: "string", Value: "a|b|c"}})
	if got.Candidates != 1 || got.Normalized != 0 {
		t.Errorf("want no match, got %+v", got)
	}
}

func TestInputsUpTo_shouldTakeDistinctInputsSentByTheStage(t *testing.T) {
	sent := []stageend.Sent{
		{Stage: 3, Counterexample: protocol.Counterexample{Input: "a|b"}},
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.Uncallable}},
		{Stage: 5, Counterexample: protocol.Counterexample{Input: "a|b", Mode: 1}},
		{Stage: 5, Counterexample: protocol.Counterexample{Input: "?a.b"}},
		{Stage: 9, Counterexample: protocol.Counterexample{Input: "!a"}},
	}
	got := overfit.InputsUpTo(sent, 5)
	if len(got) != 2 || got[0] != "a|b" || got[1] != "?a.b" {
		t.Errorf("want [a|b ?a.b], got %v", got)
	}
}

func TestFormatRows(t *testing.T) {
	got := overfit.FormatRows([]overfit.Row{{Stage: 4, Sent: 5, Result: overfit.Result{Candidates: 3, Exact: 1, Normalized: 2}}})
	if want := "stage\tsent\tcandidates\texact\tnormalized\n4\t5\t3\t1\t2\n"; got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestRunLiterals_shouldExtractStringTemplateAndRegexLiterals(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts a container")
	}
	// setup
	dir := t.TempDir()
	src := "// \"a comment|x\"\nconst k = 'Array.<?string>';\nconst t = `a|b`;\nconst u = `x${k}y`;\nconst r = /^\\{a:b\\}$/i;\nconst d = 4 / 2 / 1;\n"
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "index.ts"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs("literals.mjs")

	// execute
	got, err := overfit.RunLiterals(env.AgentImage, script, []overfit.Dir{{Path: dir, Files: []string{"src/index.ts"}}})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []overfit.Literal{{Kind: "string", Value: "Array.<?string>"}, {Kind: "template", Value: "a|b"}, {Kind: "template", Value: "x"}, {Kind: "template", Value: "y"}, {Kind: "regex", Value: `/^\{a:b\}$/i`}}
	if len(got) != 1 || len(got[0]) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[0][i] != want[i] {
			t.Errorf("%d: want %+v, got %+v", i, want[i], got[0][i])
		}
	}
}
