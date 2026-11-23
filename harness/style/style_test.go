package style_test

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
	"github.com/Kuniwak/tdd-expt/harness/style"
)

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTargets_shouldTakeTheMilestonesAndTheLastStage(t *testing.T) {
	// execute
	got := style.Targets([]int{1, 2, 18, 19, 20, 27, 28, 29, 30})

	// assert
	if want := []int{19, 28, 30}; !equal(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
	if got := style.Targets([]int{1, 2, 19}); !equal(got, []int{19}) {
		t.Errorf("a last stage that is a milestone appears once, got %v", got)
	}
	if got := style.Targets(nil); len(got) != 0 {
		t.Errorf("no completed stage, no target, got %v", got)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBlind_shouldCopyOnlyTheBodyUnderShuffledIDsAndKeepTheKeyApart(t *testing.T) {
	// setup: two records of a pair (group T and C) at one stage each
	src := t.TempDir()
	for _, g := range []string{"T", "C"} {
		write(t, src, g+"/src/index.ts", "export function parse() {} // "+g)
		write(t, src, g+"/test/parse.test.ts", "import 'node:test'")
		write(t, src, g+"/CLAUDE.md", "TDD")
	}
	items := []style.Item{
		{Record: "runs/pair1/a/T", Stage: 19, Dir: filepath.Join(src, "T"), Body: []string{"src/index.ts"}},
		{Record: "runs/pair1/a/C", Stage: 19, Dir: filepath.Join(src, "C"), Body: []string{"src/index.ts"}},
	}
	out := t.TempDir()

	// execute
	ids, err := style.Blind(items, out, rand.New(rand.NewPCG(1, 2)))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || !((ids[0] == "s0001" && ids[1] == "s0002") || (ids[0] == "s0002" && ids[1] == "s0001")) {
		t.Fatalf("want s0001 and s0002 in some order, got %v", ids)
	}
	for _, id := range ids {
		if strings.Contains(id, "T") || strings.Contains(id, "C") || strings.Contains(id, "pair") {
			t.Errorf("an id must not show the record: %q", id)
		}
		entries, _ := os.ReadDir(filepath.Join(out, "items", id))
		if len(entries) != 1 || entries[0].Name() != "src" {
			t.Errorf("item %s: want only the body (src), got %v", id, entries)
		}
	}
	key, err := os.ReadFile(filepath.Join(out, "key.tsv"))
	if err != nil || !strings.Contains(string(key), "runs/pair1/a/T\t19") {
		t.Errorf("want the key in key.tsv, got %q, %v", key, err)
	}
	if _, err := os.Stat(filepath.Join(out, "items", "key.tsv")); err == nil {
		t.Error("the key must stay outside the items")
	}
}

func TestPrompt_shouldAppendTheBodyFilesToTheFixedPrompt(t *testing.T) {
	// setup
	dir := t.TempDir()
	write(t, dir, "src/index.ts", "export function parse() {}\n")
	write(t, dir, "src/lex.ts", "export const lex = 1;\n")

	// execute
	got, err := style.Prompt(dir)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, style.Template) {
		t.Error("want the fixed prompt first")
	}
	i, j := strings.Index(got, "### src/index.ts"), strings.Index(got, "### src/lex.ts")
	if i < 0 || j < i || !strings.Contains(got, "```ts\nexport const lex = 1;\n```") {
		t.Errorf("want the files in path order in fences, got %q", got[len(style.Template):])
	}
}

func TestTemplate_shouldNotMentionTheGroupsOrTests(t *testing.T) {
	for _, w := range []string{"TDD", "テスト駆動", "群", "CLAUDE.md"} {
		if strings.Contains(style.Template, w) {
			t.Errorf("the prompt mentions %q", w)
		}
	}
	for _, c := range style.Categories {
		if !strings.Contains(style.Template, "`"+c+"`") {
			t.Errorf("the prompt lacks category %q", c)
		}
	}
}

func TestParseAnswer(t *testing.T) {
	// execute
	a, err := style.ParseAnswer("考えました。\n{\"category\": \"regex-reduction\", \"confidence\": \"high\", \"reason\": \"括弧を正規表現で縮約する\"}\n")

	// assert
	if err != nil || a.Category != "regex-reduction" || a.Confidence != "high" || a.Reason == "" {
		t.Errorf("want regex-reduction, got %+v, %v", a, err)
	}
	if a, err := style.ParseAnswer(`例：{"category": "other"} 答え：{"category": "pratt", "confidence": "low", "reason": "y"}`); err != nil || a.Category != "pratt" {
		t.Errorf("want the last object, got %+v, %v", a, err)
	}
	if _, err := style.ParseAnswer(`{"category": "lalr", "confidence": "high", "reason": "x"}`); err == nil {
		t.Error("want an error for an unknown category")
	}
	if _, err := style.ParseAnswer("no json"); err == nil {
		t.Error("want an error without JSON")
	}
}

func TestResultText_shouldReturnTheLastResultOfTheTranscript(t *testing.T) {
	// setup
	tr := `{"type":"system","subtype":"init"}
{"type":"result","subtype":"success","result":"first"}
{"type":"assistant"}
{"type":"result","subtype":"success","result":"{\"category\":\"pratt\"}"}
`

	// execute
	got, err := style.ResultText(strings.NewReader(tr))

	// assert
	if err != nil || got != `{"category":"pratt"}` {
		t.Errorf("want the last result, got %q, %v", got, err)
	}
	if _, err := style.ResultText(strings.NewReader(`{"type":"system"}`)); err == nil {
		t.Error("want an error without a result")
	}
}

func TestAgreement_shouldGivePercentAgreementAndCohensKappa(t *testing.T) {
	// setup: 4 items reviewed of 5 coded; 3 agree.
	llm := map[string]string{"a": "recursive-descent", "b": "recursive-descent", "c": "single-function", "d": "regex-reduction", "e": "other"}
	human := map[string]string{"a": "recursive-descent", "b": "single-function", "c": "single-function", "d": "regex-reduction"}

	// execute
	n, agree, kappa := style.Agreement(llm, human)

	// assert: po = 3/4; pe = (2*1 + 1*2 + 1*1)/16 = 5/16; kappa = (12/16 - 5/16)/(11/16) = 7/11
	if n != 4 || agree != 0.75 || math.Abs(kappa-7.0/11) > 1e-12 {
		t.Errorf("want 4, 0.75, 7/11, got %d, %v, %v", n, agree, kappa)
	}
}

func TestReviewSample_shouldTakeAFifthButAtLeastTheMinimum(t *testing.T) {
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = string(rune('A'+i%26)) + string(rune('a'+i/26))
	}
	got := style.ReviewSample(ids, rand.New(rand.NewPCG(3, 4)))
	if len(got) != 20 {
		t.Errorf("want 20 of 100, got %d", len(got))
	}
	if got := style.ReviewSample(ids[:12], rand.New(rand.NewPCG(3, 4))); len(got) != 10 {
		t.Errorf("want the minimum 10 of 12, got %d", len(got))
	}
	if got := style.ReviewSample(ids[:6], rand.New(rand.NewPCG(3, 4))); len(got) != 6 {
		t.Errorf("want all 6 of 6, got %d", len(got))
	}
}

func TestSchemes_shouldNotMentionTheGroupsAndShouldListTheirCategories(t *testing.T) {
	for _, sc := range []style.Scheme{style.Build, style.Overfit, style.TestForm} {
		for _, w := range []string{"TDD", "テスト駆動", "群", "CLAUDE.md", "テストファースト", "test-first", "test first"} {
			if strings.Contains(sc.Template, w) {
				t.Errorf("%s: the prompt mentions %q", sc.Name, w)
			}
		}
		for _, c := range sc.Categories {
			if !strings.Contains(sc.Template, "`"+c+"`") {
				t.Errorf("%s: the prompt lacks category %q", sc.Name, c)
			}
		}
	}
}

func TestSchemeByName(t *testing.T) {
	for _, name := range []string{"build", "overfit", "testform"} {
		sc, err := style.SchemeByName(name)
		if err != nil || sc.Name != name {
			t.Errorf("%s: got %+v, %v", name, sc.Name, err)
		}
	}
	if _, err := style.SchemeByName("lalr"); err == nil {
		t.Error("want an error for an unknown scheme")
	}
}

func TestScheme_ParseAnswer_shouldUseTheSchemesCategories(t *testing.T) {
	if a, err := style.Overfit.ParseAnswer(`{"category": "input-special-case", "confidence": "high", "reason": "x"}`); err != nil || a.Category != "input-special-case" {
		t.Errorf("want input-special-case, got %+v, %v", a, err)
	}
	if _, err := style.Overfit.ParseAnswer(`{"category": "pratt", "confidence": "high", "reason": "x"}`); err == nil {
		t.Error("want an error for a category of another scheme")
	}
	if a, err := style.TestForm.ParseAnswer(`{"category": "aaa", "confidence": "low", "reason": "y"}`); err != nil || a.Category != "aaa" {
		t.Errorf("want aaa, got %+v, %v", a, err)
	}
}

func TestBlind_shouldWriteTheExtraFilesOfAnItem(t *testing.T) {
	// setup
	src := t.TempDir()
	write(t, src, "src/index.ts", "export function parse() {}")
	items := []style.Item{{Record: "r", Stage: 19, Dir: src, Body: []string{"src/index.ts"}, Extra: map[string]string{"reported-inputs.txt": "受理すべき\t-\t\"a|b\"\n"}}}
	out := t.TempDir()

	// execute
	ids, err := style.Blind(items, out, rand.New(rand.NewPCG(1, 2)))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "items", ids[0], "reported-inputs.txt"))
	if err != nil || string(b) != "受理すべき\t-\t\"a|b\"\n" {
		t.Errorf("want the extra file, got %q, %v", b, err)
	}
}

func TestReportedInputs_shouldListTheInputsSentUpToTheStage(t *testing.T) {
	// setup
	sent := []stageend.Sent{
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}},
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.Uncallable, Error: "x"}},
		{Stage: 4, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}}, // sent again
		{Stage: 19, Counterexample: protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "(a", Mode: requirement.ModeClosure}},
		{Stage: 19, Counterexample: protocol.Counterexample{Outcome: protocol.Timeout, Input: "a\tb"}},
		{Stage: 20, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "z"}},
	}

	// execute
	got := style.ReportedInputs(sent, 19)

	// assert
	want := "受理すべき\t-\t\"a|b\"\n拒否すべき\tclosure\t\"(a\"\n時間切れ\t-\t\"a\\tb\"\n"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}
