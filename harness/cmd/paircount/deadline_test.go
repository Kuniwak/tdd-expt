package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestNoCaps_shouldLeaveTheCalibrationCostsUncapped(t *testing.T) {
	// setup: a trial costing far more than the caps of the pilot would let
	perStage := map[int]cost.Cost{}
	for k := 1; k <= stage.Count; k++ {
		perStage[k] = cost.Cost{Tok: 1000, Time: 10 * time.Hour}
	}
	perStage[stage.Mode] = cost.Cost{Tok: 1e6, Time: 1000 * time.Hour}

	// execute
	e := estimate(noCaps(), []map[int]cost.Cost{perStage}, stage.NoCut)

	// assert
	if e.capped != 1000*(stage.Count-1)+1e6 || e.reached != stage.Count {
		t.Errorf("want every stage at its cost, got %v dollars over %v stages", e.capped, e.reached)
	}
}

func TestTestabilityBound_shouldBeTheFixedAgentsLimits(t *testing.T) {
	usd, hours := testabilityBound()
	if usd != 20 || hours != 8 {
		t.Errorf("want 20 dollars and 8 hours (G68), got %v and %v", usd, hours)
	}
}

func TestFitsTenPairs_shouldTakeTheResetAndTheCuts(t *testing.T) {
	cases := []struct {
		cuts []map[string]any
		want bool
	}{
		{cutsOf(10, 12, 11, 13, 12, 14), true},
		{cutsOf(6, 9, 7, 9, 8, 10), true},
		{cutsOf(6, 9, 7, 9, 8, 9), false},
	}
	for i, c := range cases {
		if got := fitsTenPairs(c.cuts); got != c.want {
			t.Errorf("case %d: want %v, got %v", i, c.want, got)
		}
	}
}

func TestMainStartAfterRemaking_shouldAddTheDaysOfTheRemakingAndThePilotA(t *testing.T) {
	if got, err := mainStartAfterRemaking("2026-11-26"); err != nil || got != "2026-12-03" {
		t.Errorf("want 2026-12-03 (%d days later), got %q, %v", remakeDays, got, err)
	}
}

func TestDeadlineVerdict_shouldKeepTheSubjectWhetherOrNotTenPairsFit(t *testing.T) {
	// setup: DR-115 decision 3 withdrew the stronger subject after the
	// pilot b; the deadline test is for reference only
	for _, fits := range []bool{true, false} {
		// execute
		got := deadlineVerdict(fits)

		// assert
		if strings.Contains(got, "stronger") || strings.Contains(got, "try") {
			t.Errorf("fits %v: want no stronger subject to try, got %q", fits, got)
		}
		if !strings.Contains(got, "current subject") || !strings.Contains(got, "DR-115") {
			t.Errorf("fits %v: want the current subject kept by DR-115, got %q", fits, got)
		}
	}
}

func TestDeadlineVerdict_shouldTellWhetherTenPairsFit(t *testing.T) {
	// execute
	fit, notFit := deadlineVerdict(true), deadlineVerdict(false)

	// assert
	if !strings.Contains(fit, "would fit") || !strings.Contains(notFit, "would not fit") {
		t.Errorf("want whether 10 pairs fit, got %q and %q", fit, notFit)
	}
}
