package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// synthetic reads the caps writeSynthetic prints, as runtrial -caps does.
func synthetic(t *testing.T) cost.Caps {
	t.Helper()
	var b strings.Builder
	writeSynthetic(&b)
	var c cost.Caps
	if err := json.Unmarshal([]byte(b.String()), &c); err != nil {
		t.Fatalf("want caps.json, got %v in\n%s", err, b.String())
	}
	return c
}

func TestWriteSynthetic_shouldLeaveStage1ToFinish(t *testing.T) {
	// setup: a stage 1 far above the pilot's (a few dollars, tens of minutes)
	spent := cost.Cost{Tok: 50, Time: 5 * time.Hour}

	// execute
	c := synthetic(t)

	// assert
	if c.Stage1.Tok <= 0 || c.Stage1.Time <= 0 {
		t.Fatalf("want a stage-1 cap, which runtrial -phase main requires, got %+v", c.Stage1)
	}
	if c.Reached(1, spent) {
		t.Errorf("want stage 1 not truncated at %+v, got the caps %v dollars and %v", spent, c.TokCap(1), c.TimeCap(1))
	}
}

func TestWriteSynthetic_shouldTruncateTheFirstTurnOfEveryLaterStageAtTheTokenCap(t *testing.T) {
	// setup: the first API call of a turn, far less than any real one (a
	// hundred input tokens at the Opus 5.5 price)
	tok := cost.Tokens{Input: 100}.Cost(cost.Opus55)
	for _, cut := range []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		c := synthetic(t)
		c.Plan = stage.PlanOf(cut)
		for _, k := range c.Plan.Stages()[1:] {
			// execute
			got := tok >= c.TokCap(k)

			// assert
			if !got {
				t.Errorf("cut %v, stage %d: want the turn stopped at the token cap, got the cap %v dollars", cut, k, c.TokCap(k))
			}
		}
	}
}

func TestWriteSynthetic_shouldLeaveTheTurnTimeToTheTokenCap(t *testing.T) {
	// setup: Claude Code starts and makes its first API call well within
	// ten minutes, even after a few of its own retries; a turn stopped at
	// the time cap before it starts has no session and is a harness fault
	spent := 10 * time.Minute
	for _, cut := range []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		c := synthetic(t)
		c.Plan = stage.PlanOf(cut)
		for _, k := range c.Plan.Stages()[1:] {
			// execute
			got := c.TimeCap(k)

			// assert
			if got < time.Hour || c.Reached(k, cost.Cost{Time: spent}) {
				t.Errorf("cut %v, stage %d: want a time cap of an hour or more, got %v", cut, k, got)
			}
		}
	}
}

func TestWriteSynthetic_shouldGiveTheTrialAWaitBudget(t *testing.T) {
	// execute
	c := synthetic(t)

	// assert: the pauses before resending have the budget of stage 1's
	// time cap, so a short outage does not truncate stage 1 (DR-115)
	if got := c.WaitBudget(); got < time.Hour {
		t.Errorf("want a wait budget of an hour or more, got %v", got)
	}
}
