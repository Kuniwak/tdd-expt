package sample_test

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

var cutPlans = map[string]stage.Plan{
	"TypeScript cut":     stage.PlanOf(stage.CutTypeScript),
	"and JSDuck cut too": stage.PlanOf(stage.CutTypeScriptAndJSDuck),
}

// checkCutSample checks a sample of the mode or deletion stage of a plan:
// calls in the plan's modes and modeless calls only, each of them present,
// trees of the elements of the plan's last syntax stage only, whose use the
// recognizer recovers (formal-plan.md 1.5, requirement 6), requirements as
// requirement.Decide gives them in the plan, and at the deletion stage the
// deleted union among the inputs to reject.
func checkCutSample(t *testing.T, p stage.Plan, k int, cases []sample.Case, asks oracle.Asks) {
	t.Helper()
	calls := append([]requirement.Mode{requirement.ModeNone}, requirement.Modes(p)...)
	seen := map[requirement.Mode]int{}
	deleted := 0
	for _, c := range cases {
		if !slices.Contains(calls, c.Mode) {
			t.Fatalf("%q in mode %v, not a mode of the plan", c.Input, c.Mode)
		}
		seen[c.Mode]++
		if c.Tree == nil {
			continue
		}
		use := c.Tree.Use()
		for _, e := range use {
			if int(e) > p.LastSyntax() {
				t.Errorf("%q uses element %d after the plan's last syntax stage %d", c.Input, e, p.LastSyntax())
			}
		}
		got, generated := generator.Recognize(c.Input)
		slices.Sort(got)
		want := slices.Clone(use)
		slices.Sort(want)
		if !generated || !slices.Equal(got, want) {
			t.Errorf("the recognizer gives %v (generated %v) for %q, the generator %v", got, generated, c.Input, want)
		}
		v, err := asks.Judge(c.Input)
		if err != nil {
			t.Fatal(err)
		}
		if r := requirement.Decide(requirement.Input{Plan: p, Stage: k, Mode: c.Mode, Generated: true, Use: use, Verdicts: v}); r != c.Want {
			t.Errorf("%q in mode %v: sample wants %v, the plan's requirement is %v", c.Input, c.Mode, c.Want, r)
		}
		if requirement.Deleted(use, k) {
			deleted++
			if c.Want != requirement.Reject {
				t.Errorf("deleted union %q: want reject, got %v", c.Input, c.Want)
			}
		}
	}
	for _, m := range calls {
		if seen[m] == 0 {
			t.Errorf("no call in mode %v", m)
		}
	}
	if k == stage.Deletion && deleted == 0 {
		t.Error("the deletion stage's sample lacks the deleted union")
	}
}

func TestDrawIn_theModeAndDeletionStagesAfterACut(t *testing.T) {
	asks := typoSensitive()
	for name, p := range cutPlans {
		for _, k := range p.Stages()[p.Position(stage.Mode)-1:] {
			t.Run(name+"/"+stageName(k), func(t *testing.T) {
				// execute
				cases, rep, err := sample.DrawIn(p, rand.New(rand.NewPCG(uint64(k), 7)), k, protocol.Milestone, asks)

				// assert
				if err != nil {
					t.Fatal(err)
				}
				if len(cases) != sample.MilestoneSize.Valid+sample.MilestoneSize.Invalid || rep.Filled != 0 {
					t.Errorf("want a full sample, got %d cases (report %+v)", len(cases), rep)
				}
				checkCutSample(t, p, k, cases, asks)
			})
		}
	}
}

func TestDrawIn_aStageACutLeavesShouldDrawTheSampleOfTheFullPlan(t *testing.T) {
	// Samples of the syntax stages drawn in advance serve every plan.
	for name, p := range cutPlans {
		for _, tc := range []struct {
			k     int
			scope protocol.Scope
		}{{20, protocol.PerTurn}, {p.LastSyntax(), protocol.Milestone}} {
			t.Run(name+"/"+stageName(tc.k), func(t *testing.T) {
				// execute
				cut, _, err := sample.DrawIn(p, rand.New(rand.NewPCG(5, 5)), tc.k, tc.scope, typoSensitive())
				full, _, err2 := sample.Draw(rand.New(rand.NewPCG(5, 5)), tc.k, tc.scope, typoSensitive())

				// assert
				if err != nil || err2 != nil {
					t.Fatal(err, err2)
				}
				a, _ := json.Marshal(cut)
				b, _ := json.Marshal(full)
				if string(a) != string(b) {
					t.Error("the sample differs from the full plan's")
				}
			})
		}
	}
}

func TestDrawIn_shouldPanicAtAStageOutsideThePlan(t *testing.T) {
	// assert
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()

	// execute
	_, _, _ = sample.DrawIn(stage.PlanOf(stage.CutTypeScript), rand.New(rand.NewPCG(1, 1)), 35, protocol.PerTurn, typoSensitive())
}

func TestStore_shouldNotServeTheModeStageOfAnotherPlan(t *testing.T) {
	// setup: a sample of stage 42 drawn for the full plan
	dir := t.TempDir()
	key := sample.Key{Pair: 1001, Stage: stage.Mode, N: 0}
	full := sample.Store{Dir: dir}
	st, err := full.Get(key, protocol.Milestone, typoSensitive())
	if err != nil {
		t.Fatal(err)
	}
	if err := full.Save(key, st); err != nil {
		t.Fatal(err)
	}
	cut := sample.Store{Dir: dir, Plan: stage.PlanOf(stage.CutTypeScript)}

	// execute
	_, ok, err := cut.Load(key)
	got, err2 := cut.Get(key, protocol.Milestone, typoSensitive())
	_, okFull, err3 := full.Load(key)

	// assert
	if err != nil || err2 != nil || err3 != nil {
		t.Fatal(err, err2, err3)
	}
	if ok {
		t.Error("the cut plan's store serves the full plan's sample")
	}
	if !okFull {
		t.Error("the full plan's store does not serve its own sample")
	}
	for _, c := range got.Cases {
		if c.Mode == requirement.ModeTS {
			t.Fatalf("the cut plan's sample has a call in the TypeScript mode: %q", c.Input)
		}
	}
}

func TestStore_shouldServeTheSyntaxStagesToEveryPlan(t *testing.T) {
	// setup
	dir := t.TempDir()
	key := sample.Key{Pair: 1001, Stage: 20, N: 0}
	full := sample.Store{Dir: dir}
	st, err := full.Get(key, protocol.PerTurn, typoSensitive())
	if err != nil {
		t.Fatal(err)
	}
	if err := full.Save(key, st); err != nil {
		t.Fatal(err)
	}

	// execute
	_, ok, err := sample.Store{Dir: dir, Plan: stage.PlanOf(stage.CutTypeScriptAndJSDuck)}.Load(key)

	// assert
	if err != nil || !ok {
		t.Errorf("want the stored sample, got ok %v, %v", ok, err)
	}
}

func TestStore_shouldServeAPlansOwnModeStage(t *testing.T) {
	// setup
	dir := t.TempDir()
	key := sample.Key{Pair: 1001, Stage: stage.Mode, N: 1}
	cut := sample.Store{Dir: dir, Plan: stage.PlanOf(stage.CutTypeScriptAndJSDuck)}
	st, err := cut.Get(key, protocol.Milestone, typoSensitive())
	if err != nil {
		t.Fatal(err)
	}
	if err := cut.Save(key, st); err != nil {
		t.Fatal(err)
	}

	// execute
	_, ok, err := cut.Load(key)
	_, okOther, err2 := sample.Store{Dir: dir, Plan: stage.PlanOf(stage.CutTypeScript)}.Load(key)
	_, okFull, err3 := sample.Store{Dir: dir}.Load(key)

	// assert
	if err != nil || err2 != nil || err3 != nil {
		t.Fatal(err, err2, err3)
	}
	if !ok || okOther || okFull {
		t.Errorf("want the sample served to its own plan only, got %v, %v, %v", ok, okOther, okFull)
	}
}
