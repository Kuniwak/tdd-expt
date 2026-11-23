package pilotb_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/pilotb"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestMergedRequest_shouldJoinTheRequestsOfTheTwoStages(t *testing.T) {
	// execute
	got := pilotb.MergedRequest(stage.TypeA, 11)

	// assert: the type-a sentences of stages 11 and 12, one after the other
	if got != stage.Request(stage.TypeA, 11)+stage.Request(stage.TypeA, 12) || got != "前置の `...` を読めるようにして。後置の `=` を読めるようにして。" {
		t.Errorf("got %q", got)
	}
}

func TestMergedOpening_shouldIntroduceTheProjectBeforeTheMergedRequest(t *testing.T) {
	// execute
	got := pilotb.MergedOpening(stage.TypeA, 11)

	// assert
	if got != stage.ProjectNote+pilotb.MergedRequest(stage.TypeA, 11) {
		t.Errorf("got %q", got)
	}
}

func TestCheckMerge_shouldNeedPairsOfStages(t *testing.T) {
	// execute and assert
	for _, r := range [][2]int{{11, 20}, {11, 12}, {13, 16}, {39, 40}} {
		if err := pilotb.CheckMerge(r[0], r[1]); err != nil {
			t.Errorf("%v: %v", r, err)
		}
	}
	for _, r := range [][2]int{{11, 19}, {12, 20}, {11, 11}, {20, 21}, {9, 10}, {41, 42}, {11, 10}, {13, 13}, {13, 15}} {
		if pilotb.CheckMerge(r[0], r[1]) == nil {
			t.Errorf("%v: want an error", r)
		}
	}
}

func TestMergedNext_shouldGoTwoStagesOnAndStopAfterTheLastPair(t *testing.T) {
	// setup
	ce := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}

	// execute
	pass := pilotb.MergedNext(stage.TypeA, 20, 13, protocol.Result{})
	back := pilotb.MergedNext(stage.TypeA, 20, 13, protocol.Result{Counterexample: &ce})
	last := pilotb.MergedNext(stage.TypeA, 20, 19, protocol.Result{})

	// assert
	if pass != (protocol.Step{Stage: 15, Message: pilotb.MergedRequest(stage.TypeA, 15)}) {
		t.Errorf("pass: %+v", pass)
	}
	if back != (protocol.Step{Stage: 13, Message: (protocol.Result{Counterexample: &ce}).Message()}) {
		t.Errorf("send-back: %+v", back)
	}
	if !last.Done || last.Stage != 19 {
		t.Errorf("last: %+v", last)
	}
}

// scorer is a fake of the scoring of the stages: the results to return per
// stage, in order, and the calls made.
type scorer struct {
	results map[int][]protocol.Result
	calls   [][3]int // stage, scope, n
}

func (s *scorer) score(k int, scope protocol.Scope, n int) (protocol.Result, error) {
	s.calls = append(s.calls, [3]int{k, int(scope), n})
	r := s.results[k][0]
	s.results[k] = s.results[k][1:]
	return r, nil
}

func TestMergedScorer_shouldScoreTheSecondStageOnlyAfterTheFirstPasses(t *testing.T) {
	// setup: stage 13 fails once, then passes; stage 14 fails once, then passes
	ce := protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}
	fail := protocol.Result{Counterexample: &ce}
	s := &scorer{results: map[int][]protocol.Result{13: {fail, {}, {}}, 14: {fail, {}}}}
	m := pilotb.NewMergedScorer(s.score, protocol.ScopeOf)

	// execute: three turns of the merged stage 13
	var got []protocol.Result
	for i := 0; i < 3; i++ {
		r, err := m.Score(13)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}

	// assert: each stage counts its own scorings
	if got[0].Counterexample == nil || got[1].Counterexample == nil || got[2].Counterexample != nil {
		t.Errorf("results: %+v", got)
	}
	want := [][3]int{{13, int(protocol.PerTurn), 0}, {13, int(protocol.PerTurn), 1}, {14, int(protocol.PerTurn), 0}, {13, int(protocol.PerTurn), 2}, {14, int(protocol.PerTurn), 1}}
	if !slices.Equal(s.calls, want) {
		t.Errorf("calls: want %v, got %v", want, s.calls)
	}
}

func TestMergedScorer_shouldUseTheScopeOfEachStageAndPassErrorsOn(t *testing.T) {
	// setup: stage 19 is a milestone; stage 20 the temporary one of pilot b
	s := &scorer{results: map[int][]protocol.Result{19: {{}}, 20: {{}}}}
	scope := func(k int) protocol.Scope { return protocol.Milestone }
	m := pilotb.NewMergedScorer(s.score, scope)

	// execute
	_, err := m.Score(19)

	// assert
	if err != nil || !slices.Equal(s.calls, [][3]int{{19, int(protocol.Milestone), 0}, {20, int(protocol.Milestone), 0}}) {
		t.Errorf("calls %v (%v)", s.calls, err)
	}
	broken := pilotb.NewMergedScorer(func(int, protocol.Scope, int) (protocol.Result, error) { return protocol.Result{}, errors.New("x") }, scope)
	if _, err := broken.Score(11); err == nil {
		t.Error("want the error of the first stage")
	}
	second := pilotb.NewMergedScorer(func(k int, _ protocol.Scope, _ int) (protocol.Result, error) {
		if k == 12 {
			return protocol.Result{}, errors.New("y")
		}
		return protocol.Result{}, nil
	}, scope)
	if _, err := second.Score(11); err == nil {
		t.Error("want the error of the second stage")
	}
}

func TestFromSummaryFrom_shouldCountTheMergedStagesFrom13(t *testing.T) {
	// setup: a merged trial records its costs at the first stage of each pair
	s := summary(0, map[int]float64{11: 100, 13: 1, 15: 2, 17: 3, 19: 4})

	// execute
	got := pilotb.FromSummaryFrom(s, pilotb.FirstCountedMerged)

	// assert
	if got.Tok != 10 || got.Tok11 != 110 || got.Truncated {
		t.Errorf("got %+v", got)
	}
}

func TestCostlier_shouldPutAMergedTrialTruncatedAtTheFirstPairOnTop(t *testing.T) {
	// setup: truncated in the first pair (stages 11 and 12), and at 13
	first := pilotb.FromSummaryFrom(summary(11, map[int]float64{11: 50}), pilotb.FirstCountedMerged)
	later := pilotb.FromSummaryFrom(summary(13, map[int]float64{11: 1, 13: 500}), pilotb.FirstCountedMerged)
	unmerged := pilotb.FromSummary(summary(12, map[int]float64{11: 1, 12: 500}))

	// assert
	if !pilotb.Costlier(first, later, pilotb.Tokens) || pilotb.Costlier(later, first, pilotb.Tokens) {
		t.Error("want the trial truncated in the first pair above")
	}
	if pilotb.Costlier(pilotb.Trial{Tok: 1000}, unmerged, pilotb.Tokens) || !pilotb.Costlier(unmerged, pilotb.Trial{Tok: 1000}, pilotb.Tokens) {
		t.Error("an unmerged trial truncated at 12 has observed a counted stage")
	}
}
