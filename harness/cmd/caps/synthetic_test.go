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

func TestWriteSynthetic_shouldTruncateTheFirstTurnOfEveryLaterStage(t *testing.T) {
	// setup: a turn of a cent and a second, less than any real turn
	spent := cost.Cost{Tok: 0.01, Time: time.Second}
	for _, cut := range []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		c := synthetic(t)
		c.Plan = stage.PlanOf(cut)
		for _, k := range c.Plan.Stages()[1:] {
			// execute
			got := c.Reached(k, spent)

			// assert
			if !got {
				t.Errorf("cut %v, stage %d: want the turn truncated, got the caps %v dollars and %v", cut, k, c.TokCap(k), c.TimeCap(k))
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
