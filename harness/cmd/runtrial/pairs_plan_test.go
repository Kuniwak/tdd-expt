package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// runtrialPlans returns the -stage-plan argument of every logged runtrial,
// or "" for one without it.
func runtrialPlans(t *testing.T, log string) []string {
	t.Helper()
	args, _ := procs(t, log)
	var out []string
	for _, a := range args {
		if a[0] != "runtrial" {
			continue
		}
		plan := ""
		if i := slices.Index(a, "-stage-plan"); i >= 0 && i+1 < len(a) {
			plan = a[i+1]
		}
		out = append(out, plan)
	}
	return out
}

func TestPairsScript_shouldPassThePlanOfTheRunsDirectoryToEveryTrial(t *testing.T) {
	// setup
	bin, path, log := pairsBin(t)
	runs := t.TempDir()
	plan := filepath.Join(runs, stage.PlanFile)
	if err := os.WriteFile(plan, stage.PlanOf(stage.CutTypeScript).Format(), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	runPairs(t, runs, bin, path)

	// assert
	got := runtrialPlans(t, log)
	if len(got) != 4 {
		t.Fatalf("want 4 trials, got %d", len(got))
	}
	for _, p := range got {
		if p != plan {
			t.Errorf("want -stage-plan %s, got %q", plan, p)
		}
	}
}

func TestPairsScript_shouldRunEveryStageOutsideTheMainPhaseWithoutAPlan(t *testing.T) {
	// setup
	bin, path, log := pairsBin(t)

	// execute
	runPairs(t, t.TempDir(), bin, path)

	// assert
	for _, p := range runtrialPlans(t, log) {
		if p != "" {
			t.Errorf("want no -stage-plan, got %q", p)
		}
	}
}

func TestPairsScript_shouldNotStartTheMainPhaseWithoutAPlan(t *testing.T) {
	// setup: the main phase's plan comes from cmd/paircount (plan 3.4, G79)
	bin, path, log := pairsBin(t)
	runs := t.TempDir()
	caps := filepath.Join(t.TempDir(), "caps.json")
	_ = os.WriteFile(caps, []byte("{}"), 0o644)
	cmd := exec.Command("bash", "../../scripts/pairs.sh", "main", "1001", "1001", runs, "/dev/null", "", caps)
	cmd.Env = append(os.Environ(), "PAIRS_BIN="+bin, "PATH="+path)

	// execute
	out, err := cmd.CombinedOutput()

	// assert
	if err == nil || !strings.Contains(string(out), stage.PlanFile) {
		t.Errorf("want a refusal naming %s, got %v: %s", stage.PlanFile, err, out)
	}
	if n := len(runtrialPlans(t, log)); n != 0 {
		t.Errorf("want no trial, got %d", n)
	}
}
