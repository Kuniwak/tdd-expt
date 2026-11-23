package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestDecision_shouldGiveTheIndexOfTheChosenCut(t *testing.T) {
	testCases := map[string]struct {
		cuts []map[string]any
		want int
	}{
		"every stage":           {cutsOf(10, 12, 13, 15, 16, 18), 0},
		"the TypeScript cut":    {cutsOf(7, 9, 8, 10, 11, 13), 1},
		"the JSDuck cut":        {cutsOf(5, 6, 6, 7, 7, 9), 2},
		"every stage with 8":    {cutsOf(7, 8, 8, 9, 8, 9), 0},
		"no main experiment":    {cutsOf(4, 5, 5, 6, 6, 7), -1},
		"the JSDuck cut for 10": {cutsOf(5, 6, 7, 9, 9, 10), 2},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			_, got := decision(tc.cuts)

			// assert
			if got != tc.want {
				t.Errorf("want %d, got %d", tc.want, got)
			}
		})
	}
}

func TestWriteStagePlan_shouldWriteThePlanOfTheChosenCut(t *testing.T) {
	for i, c := range estimatedCuts {
		t.Run(c.String(), func(t *testing.T) {
			// setup
			path := filepath.Join(t.TempDir(), stage.PlanFile)

			// execute
			err := writeStagePlan(path, i)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			got, err := stage.LoadPlan(path)
			if err != nil || got != stage.PlanOf(c) {
				t.Errorf("want the plan of %v, got %v (%v)", c, got.Cut(), err)
			}
		})
	}
}

func TestWriteStagePlan_shouldWriteNoPlanWithoutAMainExperiment(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), stage.PlanFile)

	// execute
	err := writeStagePlan(path, -1)

	// assert
	if err == nil {
		t.Error("want an error")
	}
	if _, serr := os.Stat(path); serr == nil {
		t.Error("want no file")
	}
}

func TestEstimate_shouldCapTheStagesAtTheirPositionAfterACut(t *testing.T) {
	// setup: c^_k = k dollars, so the mode stage's cap is 3 * 10 * 42 = 1260
	// in the full plan and 3 * 10 * 33 = 990 after the TypeScript cut, the
	// caps its trials run under.
	e := cost.Extrapolation{Slope: 1}
	caps := cost.Caps{Tok: e, Time: e, Stage1: cost.Cost{Tok: 1, Time: time.Second}}
	trial := map[int]cost.Cost{}
	for k := 1; k <= stage.Count; k++ {
		trial[k] = cost.Cost{Tok: 0.1, Time: time.Second}
	}
	trial[stage.Mode] = cost.Cost{Tok: 1000, Time: time.Second}

	// execute
	full := estimate(caps, []map[int]cost.Cost{trial}, stage.NoCut)
	cut := estimate(caps, []map[int]cost.Cost{trial}, stage.CutTypeScript)

	// assert
	if full.reached != 43 || cut.reached != 33 {
		t.Errorf("want 43 and 33 stages reached, got %v and %v", full.reached, cut.reached)
	}
	if want := 0.1*32 + 990; cut.capped < want-1e-6 || cut.capped > want+1e-6 {
		t.Errorf("want the cut trial's cost %v, got %v", want, cut.capped)
	}
	if want := 0.1*42 + 1000; full.capped < want-1e-6 || full.capped > want+1e-6 {
		t.Errorf("want the full trial's cost %v, got %v", want, full.capped)
	}
	if cut.keptTime != 34 || cut.allTime != 43 {
		t.Errorf("want 34 of 43 seconds kept, got %v of %v", cut.keptTime, cut.allTime)
	}
}

func TestMeasuredPoints_shouldBeTheEndsOfTheSchoolsLeft(t *testing.T) {
	// assert
	got := []int{measuredPoints(stage.NoCut), measuredPoints(stage.CutTypeScript), measuredPoints(stage.CutTypeScriptAndJSDuck)}
	if got[0] != 4 || got[1] != 3 || got[2] != 2 {
		t.Errorf("want 4, 3 and 2 points, got %v", got)
	}
}
