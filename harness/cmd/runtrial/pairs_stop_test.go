package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// runMain runs pairs.sh in the main phase for pairs first..last on the day
// today (PAIRS_TODAY), with a plan and a caps file, and returns its output.
func runMain(t *testing.T, runs, bin, path, first, last, today string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(runs, stage.PlanFile), stage.Full.Format(), 0o644); err != nil {
		t.Fatal(err)
	}
	caps := filepath.Join(t.TempDir(), "caps.json")
	if err := os.WriteFile(caps, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := pairsCmd(bin, path, []string{"main", first, last, runs, "/dev/null", "", caps}, "PAIRS_TODAY="+today)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pairs.sh: %v\n%s", err, out)
	}
	return string(out)
}

func TestPairsScript_shouldStartNoPairOfTheMainPhaseAfterSixDaysBeforeTheDeadline(t *testing.T) {
	// setup: the deadline is 2026-12-21; the last day to start a pair is
	// 2026-12-15 (DR-116, decision 2)
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	runs := t.TempDir()

	// execute
	out := runMain(t, runs, bin, path, "1001", "1002", "2026-12-16")

	// assert
	if n := len(runtrialPlans(t, log)); n != 0 {
		t.Errorf("want no trial, got %d", n)
	}
	if !strings.Contains(out, "2026-12-15") {
		t.Errorf("want the log to name the last day to start a pair, got %s", out)
	}
	if _, err := os.Stat(filepath.Join(runs, "pair1001")); err == nil {
		t.Error("want no directory of pair 1001")
	}
}

func TestPairsScript_shouldStartPairsOfTheMainPhaseUntilTheLastDay(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)

	// execute
	runMain(t, t.TempDir(), bin, path, "1001", "1001", "2026-12-15")

	// assert
	if n := len(runtrialPlans(t, log)); n != 2 {
		t.Errorf("want the two trials of pair 1001, got %d", n)
	}
}

func TestPairsScript_shouldStartNoNewAttemptOfTheMainPhaseAfterTheLastDay(t *testing.T) {
	// setup: pair 1001 stopped in its first attempt (a power loss) and the
	// script is started again after the last day: the pair is not redone
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	runs := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runs, "pair1001", "attempt1"), 0o755); err != nil {
		t.Fatal(err)
	}

	// execute
	runMain(t, runs, bin, path, "1001", "1001", "2026-12-16")

	// assert
	if n := len(runtrialPlans(t, log)); n != 0 {
		t.Errorf("want no trial, got %d", n)
	}
	if _, err := os.Stat(filepath.Join(runs, "pair1001", "attempt2")); err == nil {
		t.Error("want no second attempt")
	}
}

func TestPairsScript_shouldNotStopTheOtherPhasesAfterTheLastDay(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)

	// execute
	runPairs(t, t.TempDir(), bin, path, "PAIRS_TODAY=2026-12-20")

	// assert
	if n := len(runtrialPlans(t, log)); n != 4 {
		t.Errorf("want the 4 trials of the pilot's pairs 1 and 2, got %d", n)
	}
}

func TestPairsScript_shouldRecordAPairStoppedInItsFourthAttemptAsMissing(t *testing.T) {
	// setup: pair 1 stopped in its fourth attempt (a power loss); every
	// attempt directory counts as an attempt with a harness-side fault
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	runs := t.TempDir()
	for _, a := range []string{"attempt1", "attempt2", "attempt3", "attempt4"} {
		if err := os.MkdirAll(filepath.Join(runs, "pair1", a), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	cmd := pairsCmd(bin, path, []string{"pilot", "1", "1", runs, "/dev/null"})
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pairs.sh: %v\n%s", err, out)
	}

	// assert: no attempt is run, and the pair is missing
	if n := len(runtrialPlans(t, log)); n != 0 {
		t.Errorf("want no trial, got %d", n)
	}
	for _, a := range []string{"attempt5", "attempt4/groups.tsv"} {
		if _, err := os.Stat(filepath.Join(runs, "pair1", a)); err == nil {
			t.Errorf("want no %s", a)
		}
	}
	if missing := lines(t, filepath.Join(runs, "missing.txt")); len(missing) != 1 || !strings.HasPrefix(missing[0], "1 ") {
		t.Errorf("want pair 1 missing, got %q", missing)
	}
}
