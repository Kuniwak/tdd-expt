package main

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

// assertBlind fails unless err names the record by pair and attempt only
// (blinding, G42; independent audit).
func assertBlind(t *testing.T, err error, label string) {
	t.Helper()
	if err == nil || strings.Contains(err.Error(), "/T") || strings.Contains(err.Error(), "/C") || !strings.Contains(err.Error(), label) {
		t.Errorf("want an error naming %s only, got %v", label, err)
	}
}

func TestCalibrationTrials_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: the T trial has summary.json but no probe.json, the C trial
	// nothing at all
	runs := t.TempDir()
	if err := os.WriteFile(filepath.Join(runs, "done.txt"), []byte("201 a attempt1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(runs, "pair201", "attempt1", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "summary.json"), []byte(`{"summary":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, _, err := calibrationTrials(runs, false)

	// assert
	assertBlind(t, err, "pair 201 attempt1")

	// and without summary.json
	if err := os.Rename(filepath.Join(rec, "summary.json"), filepath.Join(rec, "x")); err != nil {
		t.Fatal(err)
	}
	_, _, err = calibrationTrials(runs, false)
	assertBlind(t, err, "pair 201 attempt1")
}

func TestSevenDayUse_shouldNameAnUnreadableTranscriptWithoutItsGroup(t *testing.T) {
	// setup: a transcript that cannot be opened
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair201", "attempt1", "C")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "transcript.jsonl"), nil, 0o000); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := sevenDayUse(runs)

	// assert
	assertBlind(t, err, "pair 201 attempt1")
}

// rateLimitEvent is a line of a transcript with the seven-day window's
// utilization u of the window resetting at 1000.
func rateLimitEvent(u float64) string {
	return `{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"seven_day":{"utilization":` + strconv.FormatFloat(u, 'f', -1, 64) + `,"resetsAt":1000}}}}` + "\n"
}

func TestSevenDayUse_shouldReadTheRecordsOfBothLayouts(t *testing.T) {
	// setup: a calibration pair in the layout before DR-109 (T and C) and
	// one with random record names and a groups file (DR-109); the window
	// rises from 0.1 to 0.3 over the four trials
	runs := t.TempDir()
	write := func(rel, s string) {
		t.Helper()
		p := filepath.Join(runs, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pair201/attempt1/T/transcript.jsonl", rateLimitEvent(0.1))
	write("pair201/attempt1/C/transcript.jsonl", rateLimitEvent(0.15))
	write("pair202/attempt1/groups.tsv", "0a1b2c3d4e5f\tC\nf5e4d3c2b1a0\tT\n")
	write("pair202/attempt1/0a1b2c3d4e5f/transcript.jsonl", rateLimitEvent(0.2))
	write("pair202/attempt1/f5e4d3c2b1a0/transcript.jsonl", rateLimitEvent(0.3))

	// execute
	used, err := sevenDayUse(runs)

	// assert
	if err != nil || math.Abs(used-0.2) > 1e-9 {
		t.Errorf("want 0.2 from the trials of both layouts, got %v, %v", used, err)
	}
}

func TestSevenDayUse_shouldSkipATrialWithoutATranscript(t *testing.T) {
	// setup: an attempt of the old layout whose C trial left no transcript
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair201", "attempt1", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "transcript.jsonl"), []byte(rateLimitEvent(0.1)+rateLimitEvent(0.4)), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	used, err := sevenDayUse(runs)

	// assert
	if err != nil || math.Abs(used-0.3) > 1e-9 {
		t.Errorf("want 0.3 from the T trial alone, got %v, %v", used, err)
	}
}

// cutsOf makes the cuts as main writes them: pairs without the reset of the
// seven-day window and pairs_with_reset with it, for no cut, the TypeScript
// cut, and the TypeScript and JSDuck cut.
func cutsOf(pairs ...int) []map[string]any {
	names := []string{"none", "typescript", "typescript+jsduck"}
	var out []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, map[string]any{"cut": names[i/2], "pairs": pairs[i], "pairs_with_reset": pairs[i+1]})
	}
	return out
}

func TestDecide_shouldRunEveryStageWhenTheTargetWithoutTheResetReaches10(t *testing.T) {
	// setup: the target |P| leaves the reset out (DR-108, the decisions
	// after the independent audit, 1)
	got := decide(cutsOf(10, 12, 13, 15, 16, 18))

	// assert
	if !strings.Contains(got, "every stage") || !strings.Contains(got, "10 pairs") || strings.Contains(got, "reset") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldUseTheResetBeforeCuttingStages(t *testing.T) {
	// setup: 9 pairs without the reset, 11 with it
	got := decide(cutsOf(9, 11, 12, 14, 15, 17))

	// assert
	if !strings.Contains(got, "use the reset") || !strings.Contains(got, "every stage") || !strings.Contains(got, "11 pairs") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldCutStagesWhenTheResetDoesNotReach10(t *testing.T) {
	// setup: 9 pairs with the reset; the TypeScript cut reaches 10 (G35;
	// the deadline is not extended, DR-108, 2)
	got := decide(cutsOf(7, 9, 8, 10, 11, 13))

	// assert
	if !strings.Contains(got, "use the reset") || !strings.Contains(got, `cut "typescript"`) || !strings.Contains(got, "10 pairs") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldTakeTheFirstCutReaching8WhenNoneReaches10(t *testing.T) {
	// setup: fewer than 8 with every stage, even with the reset
	got := decide(cutsOf(5, 6, 6, 7, 7, 9))

	// assert
	if !strings.Contains(got, `cut "typescript+jsduck"`) || !strings.Contains(got, "9 pairs") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldKeepEveryStageWhenItReaches8AndNoCutReaches10(t *testing.T) {
	// setup
	got := decide(cutsOf(7, 8, 8, 9, 8, 9))

	// assert
	if !strings.Contains(got, "every stage") || !strings.Contains(got, "8 pairs") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldRunNoMainExperimentBelow8WithEveryCut(t *testing.T) {
	// setup
	got := decide(cutsOf(4, 5, 5, 6, 6, 7))

	// assert
	if !strings.Contains(got, "no main experiment") {
		t.Errorf("got %q", got)
	}
}

func TestDecide_shouldNeverAskForAPlanUpgradeOrALaterDeadline(t *testing.T) {
	// setup: the account is on the Ultra plan already and the deadline stays
	// (DR-108, the decisions after the independent audit, 1 and 2)
	for _, cuts := range [][]map[string]any{cutsOf(10, 12, 13, 15, 16, 18), cutsOf(9, 11, 12, 14, 15, 17), cutsOf(7, 9, 8, 10, 11, 13), cutsOf(5, 6, 6, 7, 7, 9), cutsOf(4, 5, 5, 6, 6, 7)} {
		got := decide(cuts)
		if strings.Contains(got, "upgrade") || strings.Contains(got, "ask") || strings.Contains(got, "deadline") {
			t.Errorf("got %q", got)
		}
	}
}

func TestSevenDayUse_shouldFailOnAMalformedGroupsFile(t *testing.T) {
	// setup: a groups file that does not name one trial of each group
	runs := t.TempDir()
	a := filepath.Join(runs, "pair201", "attempt1")
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a, "groups.tsv"), []byte("0a1b2c3d4e5f\tT\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := sevenDayUse(runs)

	// assert
	if err == nil || !strings.Contains(err.Error(), "groups.tsv") {
		t.Errorf("want the error of the groups file, got %v", err)
	}
}
