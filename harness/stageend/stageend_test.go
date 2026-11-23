package stageend_test

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

func TestClassify_shouldTellTheStagesElementFromEarlierOnesAndInvalidInputs(t *testing.T) {
	cases := []struct {
		k    int
		in   string
		mode requirement.Mode
		want stageend.Class
	}{
		{3, "a|b", requirement.ModeNone, stageend.New},     // uses e_3, the union
		{3, "a.b", requirement.ModeNone, stageend.Old},     // only e_1 and e_2
		{3, "a|", requirement.ModeNone, stageend.Invalid},  // outside the generator's language
		{1, "a", requirement.ModeNone, stageend.New},       // stage 1: the name is e_1
		{42, "a", requirement.ModeNone, stageend.Old},      // stage 42: a modeless call
		{42, "a", requirement.ModeJSDoc, stageend.New},     // stage 42: a call in a mode
		{43, "a/b", requirement.ModeNone, stageend.New},    // stage 43: the deleted "/" union
		{43, "a|b", requirement.ModeClosure, stageend.Old}, // stage 43: a mode call without "/"
		{43, "a/b", requirement.ModeTS, stageend.New},      // stage 43: "/" in a mode
		{43, "(a", requirement.ModeNone, stageend.Invalid}, // invalid at every stage
		{31, "a/b", requirement.ModeNone, stageend.New},    // e_31 is the "/" union
		{32, "a/b", requirement.ModeNone, stageend.Old},    // ... and old one stage later
	}
	for _, c := range cases {
		if got := stageend.Classify(c.k, c.in, c.mode); got != c.want {
			t.Errorf("Classify(%d, %q, %v): want %v, got %v", c.k, c.in, c.mode, c.want, got)
		}
	}
}

func TestClass_String(t *testing.T) {
	for c, want := range map[stageend.Class]string{stageend.New: "new", stageend.Old: "old", stageend.Invalid: "invalid"} {
		if c.String() != want {
			t.Errorf("want %q, got %q", want, c.String())
		}
	}
}

func TestRand_shouldBeTheSameForBothTrialsAndApartFromTheScoringSamples(t *testing.T) {
	a, b := stageend.Rand(7, 19).Uint64(), stageend.Rand(7, 19).Uint64()
	if a != b {
		t.Error("the same pair and stage must give the same source")
	}
	for _, other := range []uint64{stageend.Rand(8, 19).Uint64(), stageend.Rand(7, 20).Uint64(),
		sample.Key{Pair: 7, Stage: 19, N: 0}.Rand().Uint64(), sample.Key{Pair: 7, Stage: 19, N: 0}.PickRand().Uint64()} {
		if other == a {
			t.Error("the source must differ from other pairs, stages, and the scoring's sources")
		}
	}
}

type fakeCall map[string]scorer.Outcome

func (f fakeCall) call(in string, _ requirement.Mode) (scorer.Result, error) {
	return scorer.Result{Outcome: f[in]}, nil
}

func TestMeasure_shouldCountWrongAnswersAmongDecidedInputsByClass(t *testing.T) {
	// setup: stage 3; two new inputs, one old, one invalid, one undecided.
	cases := []sample.Case{
		{Input: "a|b", Want: requirement.Accept},
		{Input: "a|c", Want: requirement.Accept},
		{Input: "a.b", Want: requirement.Accept},
		{Input: "a|", Want: requirement.Reject},
		{Input: "x", Want: requirement.None},
	}
	call := fakeCall{"a|b": scorer.Accepted, "a|c": scorer.TimedOut, "a.b": scorer.Rejected, "a|": scorer.Uncallable, "x": scorer.Rejected}

	// execute
	got, err := stageend.Measure(cases, 3, call.call)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.All != (stageend.Count{Decided: 4, Wrong: 3}) {
		t.Errorf("all: want 3 of 4 wrong, got %+v", got.All)
	}
	if got.By[stageend.New] != (stageend.Count{Decided: 2, Wrong: 1}) || got.By[stageend.Old] != (stageend.Count{Decided: 1, Wrong: 1}) ||
		got.By[stageend.Invalid] != (stageend.Count{Decided: 1, Wrong: 1}) {
		t.Errorf("by class: got %+v", got.By)
	}
	if got.TimedOut != 1 || got.Uncallable != 1 {
		t.Errorf("want one timeout and one uncallable call, got %d and %d", got.TimedOut, got.Uncallable)
	}
	if math.Abs(got.All.Rate()-0.75) > 1e-12 || !math.IsNaN(stageend.Count{}.Rate()) {
		t.Errorf("rate: want 0.75 and NaN without decided inputs, got %v", got.All.Rate())
	}
}

func TestMeasure_shouldTreatARejectedReject(t *testing.T) {
	cases := []sample.Case{{Input: "a|", Want: requirement.Reject}, {Input: "a", Want: requirement.Accept}}
	got, err := stageend.Measure(cases, 1, fakeCall{"a|": scorer.Rejected, "a": scorer.Accepted}.call)
	if err != nil || got.All != (stageend.Count{Decided: 2, Wrong: 0}) {
		t.Errorf("want no wrong answer, got %+v (%v)", got.All, err)
	}
}

func writeScore(t *testing.T, rec, dir, content string) {
	t.Helper()
	p := filepath.Join(rec, "scoring", dir)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(filepath.Join(p, "score.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCounterexamples_shouldReadTheSampleScoringsInOrderWithoutRechecks(t *testing.T) {
	// setup
	rec := t.TempDir()
	writeScore(t, rec, "19-000", `{"result":{"Counterexample":{"Outcome":1,"Input":"(a","Mode":0},"More":[{"Outcome":0,"Input":"a.b","Mode":2}]}}`)
	writeScore(t, rec, "03-001", `{"recheck":true,"result":{"Counterexample":{"Outcome":0,"Input":"a|b","Mode":0}}}`)
	writeScore(t, rec, "03-000", `{"result":{"Counterexample":{"Outcome":0,"Input":"a|b","Mode":0}},"records":[]}`)
	writeScore(t, rec, "03-002", `{"result":{"Counterexample":null}}`)
	writeScore(t, rec, "03-003", `{"result":{"Counterexample":{"Outcome":3,"Input":"","Mode":0,"Error":"SyntaxError"}}}`)
	writeScore(t, rec, "04-000", "") // the scoring did not finish
	writeScore(t, rec, "notes", "")

	// execute
	got, err := stageend.Counterexamples(rec)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []stageend.Sent{
		{Stage: 3, N: 0, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}},
		{Stage: 3, N: 3, Counterexample: protocol.Counterexample{Outcome: protocol.Uncallable, Error: "SyntaxError"}},
		{Stage: 19, N: 0, Counterexample: protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "(a"}},
		{Stage: 19, N: 0, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a.b", Mode: requirement.ModeClosure}},
	}
	if len(got) != len(want) {
		t.Fatalf("want %d counterexamples, got %+v", len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: want %+v, got %+v", i, want[i], got[i])
		}
	}
}

func TestCounterexamples_shouldFailWithoutScorings(t *testing.T) {
	if _, err := stageend.Counterexamples(t.TempDir()); err == nil {
		t.Error("want an error for a record without scoring")
	}
}

func TestCountCounterexamples_shouldClassifyEachByItsStage(t *testing.T) {
	// setup
	sent := []stageend.Sent{
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}},
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.Timeout, Input: "a.b"}},
		{Stage: 3, Counterexample: protocol.Counterexample{Outcome: protocol.Uncallable}},
		{Stage: 19, Counterexample: protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "(a"}},
		{Stage: 19, Counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"}},
	}

	// execute
	got := stageend.CountCounterexamples(sent)

	// assert
	want := []stageend.StageCounts{
		{Stage: 3, By: [3]int{1, 1, 0}, Uncallable: 1},
		{Stage: 19, By: [3]int{0, 1, 1}},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

func TestFormatRows_shouldWriteATSVWithNAWhereUndefined(t *testing.T) {
	// setup
	rows := []stageend.Row{
		{Stage: 4, Tally: stageend.Tally{All: stageend.Count{Decided: 4, Wrong: 1}, By: [3]stageend.Count{{2, 1}, {1, 0}, {1, 0}}, TimedOut: 1}},
		{Stage: 5, LoadError: true},
		{Stage: 6, Restored: true},
	}

	// execute
	got := stageend.FormatRows(rows)

	// assert
	want := "stage\tdecided\twrong\tq\tnew_decided\tnew_wrong\tq_new\told_decided\told_wrong\tq_old\tinvalid_decided\tinvalid_wrong\tq_invalid\ttimed_out\tuncallable\tload_error\trestored\n" +
		"4\t4\t1\t0.25\t2\t1\t0.5\t1\t0\t0\t1\t0\t0\t1\t0\t0\t0\n" +
		"5\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t1\t0\n" +
		"6\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t0\t1\n"
	if got != want {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
}

func TestFormatCounts(t *testing.T) {
	got := stageend.FormatCounts([]stageend.StageCounts{{Stage: 3, By: [3]int{1, 2, 3}, Uncallable: 4}})
	if want := "stage\tce_new\tce_old\tce_invalid\tce_uncallable\n3\t1\t2\t3\t4\n"; got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestClassify_shouldTreatTheLastSyntaxStageLikeTheOthers(t *testing.T) {
	// setup: inputs that use e_41, the element of the last syntax stage
	rng := rand.New(rand.NewPCG(41, 1))
	for i := 0; i < 5; i++ {
		in := generator.GenerateContaining(rng, stage.LastSyntax, generator.AppendixC, requirement.Element(stage.LastSyntax)).Print(generator.Compact)

		// execute and assert
		if got := stageend.Classify(stage.LastSyntax, in, requirement.ModeNone); got != stageend.New {
			t.Errorf("Classify(41, %q): want new, got %v", in, got)
		}
	}
}

// DR-074: the residual defect rate uses a sample of N' = 2,000 inputs of the
// milestone scope, valid and invalid 3:1, apart from every other sample.
func TestResidual_shouldDrawTwoThousandInputsFromASourceOfItsOwn(t *testing.T) {
	if stageend.ResidualSize != (sample.Size{Valid: 1500, Invalid: 500}) {
		t.Errorf("want 1500 valid and 500 invalid, got %+v", stageend.ResidualSize)
	}
	if stageend.ResidualRand(7).Uint64() != stageend.ResidualRand(7).Uint64() {
		t.Error("the same pair must give the same source")
	}
	r := stageend.ResidualRand(7).Uint64()
	for _, other := range []uint64{stageend.ResidualRand(8).Uint64(), stageend.Rand(7, 43).Uint64(), sample.Key{Pair: 7, Stage: 43}.Rand().Uint64()} {
		if r == other {
			t.Error("the residual source must differ from the others")
		}
	}
	if stageend.ResidualKey(7) == stageend.Key(7, 43) {
		t.Error("the residual sample must be kept apart from q_r(43)")
	}
}

// A16 as DR-108 decided it: the dependencies of a stage-end copy are restored
// only when the copy declares some.
func TestDeclaresDependencies(t *testing.T) {
	cases := map[string]bool{
		`{"dependencies":{"chevrotain":"^11.0.0"}}`:     true,
		`{"devDependencies":{"vitest":"^3.0.0"}}`:       true,
		`{"name":"p","scripts":{"test":"node --test"}}`: false,
		`{"dependencies":{}}`:                           false,
		`not json`:                                      false,
	}
	for pj, want := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pj), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := stageend.DeclaresDependencies(dir); got != want {
			t.Errorf("%s: want %v, got %v", pj, want, got)
		}
	}
	if stageend.DeclaresDependencies(t.TempDir()) {
		t.Error("no package.json: want false")
	}
}
