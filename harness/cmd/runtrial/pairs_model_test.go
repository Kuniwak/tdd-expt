package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// runtrialModels returns the -model argument of every logged runtrial, or
// "" for one without it.
func runtrialModels(t *testing.T, log string) []string {
	t.Helper()
	args, _ := procs(t, log)
	var out []string
	for _, a := range args {
		if a[0] != "runtrial" {
			continue
		}
		m := ""
		if i := slices.Index(a, "-model"); i >= 0 && i+1 < len(a) {
			m = a[i+1]
		}
		out = append(out, m)
	}
	return out
}

func TestPairsScript_shouldPassTheModelOfTheRunsDirectoryToEveryTrial(t *testing.T) {
	// setup: the runs directory of an extra model names it (G48)
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	runs := t.TempDir()
	if err := os.WriteFile(filepath.Join(runs, cost.ModelFile), []byte("claude-sonnet-5-5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	runPairs(t, runs, bin, path)

	// assert
	got := runtrialModels(t, log)
	if len(got) != 4 {
		t.Fatalf("want 4 trials, got %d", len(got))
	}
	for _, m := range got {
		if m != "claude-sonnet-5-5" {
			t.Errorf("want -model claude-sonnet-5-5, got %q", m)
		}
	}
}

func TestPairsScript_shouldRunTheDefaultModelWithoutAModelFile(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)

	// execute
	runPairs(t, t.TempDir(), bin, path)

	// assert: runtrial's default, Opus 5.5
	for _, m := range runtrialModels(t, log) {
		if m != "" {
			t.Errorf("want no -model, got %q", m)
		}
	}
}
