package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestStagesUnderCaps_shouldCountTheStagesAfterACut(t *testing.T) {
	// setup: generous caps; the cut removed stages 33 to 41, so stage 42
	// follows stage 32 (independent audit 4, finding 9).
	big := cost.Extrapolation{Intercept: math.Log(1e9)}
	caps := cost.Caps{Tok: big, Time: big, Stage1: cost.Cost{Tok: 1e9, Time: time.Duration(1e18)}}
	perStage := map[int]cost.Cost{}
	for k := 1; k <= 42; k++ {
		perStage[k] = cost.Cost{Tok: 1, Time: time.Second}
	}
	cut := cost.Cut(perStage, cost.CutTypeScript)

	// execute
	got := stagesUnderCaps(caps, cut)

	// assert
	if got != len(cut) {
		t.Errorf("got %d stages, want %d", got, len(cut))
	}
}

func TestUtilizationPerDollar_shouldShrinkWithALargerCurrentWindow(t *testing.T) {
	// setup: a calibration pair of 10 dollars used 20% of the Max window;
	// the Ultra window is twice as large (DR-108 addendum 5).
	got := utilizationPerDollar(0.2, 10, 2)

	// assert
	if math.Abs(got-0.01) > 1e-12 {
		t.Errorf("want 1%% of the window per dollar, got %v", got)
	}
}

func TestWindowScaleDefault_shouldBeTheUltraOverMaxRatio(t *testing.T) {
	if defaultWindowScale != 2 {
		t.Errorf("want 2 (Ultra 10x Pro over Max 5x Pro), got %v", defaultWindowScale)
	}
}

func TestPairHours_shouldLeaveOutTheUsageLimitWaitsWithoutAFiveHourWindow(t *testing.T) {
	// setup: a trial spanning 6 hours, 1.5 of them waiting for the usage
	// limit (DR-108, the continuation of addendum 5: no five-hour window)
	span, waits := 6*time.Hour, 90*time.Minute

	// assert
	if got := pairHours(span, waits, false); got != 4.5 {
		t.Errorf("without the five-hour window: want 4.5 hours, got %v", got)
	}
	if got := pairHours(span, waits, true); got != 6 {
		t.Errorf("with the five-hour window: want 6 hours, got %v", got)
	}
	if defaultFiveHourWindow {
		t.Error("want no five-hour window by default")
	}
}

func TestUsageWaits_shouldSumTheWaitsOfTheTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "turns.jsonl")
	body := `{"Stage":1,"UsageWait":3600000000000}
{"Stage":1}
{"Stage":2,"UsageWait":1800000000000}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := usageWaits(path)
	if err != nil || got != 90*time.Minute {
		t.Errorf("want 90 minutes, got %v, %v", got, err)
	}
	if _, err := usageWaits(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("want an error without turns.jsonl")
	}
}
