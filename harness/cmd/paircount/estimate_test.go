package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// TestPaircountMain runs main in a subprocess of the test binary, with the
// arguments after "--" (see runMain).
func TestPaircountMain(t *testing.T) {
	if os.Getenv("PAIRCOUNT_RUN_MAIN") != "1" {
		t.Skip("runs main only in a subprocess")
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Args = append([]string{"paircount"}, os.Args[i+1:]...)
			break
		}
	}
	main()
	os.Exit(0)
}

// runMain runs main with the arguments and decodes its JSON output.
func runMain(t *testing.T, args ...string) map[string]any {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestPaircountMain$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "PAIRCOUNT_RUN_MAIN=1")
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = ee.Stderr
		}
		t.Fatalf("paircount: %v\n%s", err, stderr)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	return m
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMain_shouldEstimateATestabilityMeasurementAtTheFixedAgentsLimits(t *testing.T) {
	// setup: a calibration pair, caps, and a pilot that decided to proceed,
	// whose testability measurements cost a dollar and an hour each
	cal := t.TempDir()
	writeFile(t, filepath.Join(cal, "done.txt"), "201 a attempt1\n")
	for i, g := range []string{"T", "C"} {
		rec := filepath.Join(cal, "pair201", "attempt1", g)
		writeFile(t, filepath.Join(rec, "probe.json"), "{}")
		writeFile(t, filepath.Join(rec, "summary.json"), `{"summary":{"PerStage":{"1":{"Tok":5,"Time":600000000000}}}}`)
		writeFile(t, filepath.Join(rec, "turns.jsonl"), "")
		writeFile(t, filepath.Join(rec, "transcript.jsonl"), rateLimitEvent(0.1+0.1*float64(i))+rateLimitEvent(0.15+0.1*float64(i)))
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(rec, "summary.json"), later, later); err != nil {
			t.Fatal(err)
		}
	}
	caps, _ := json.Marshal(cost.Caps{Tok: cost.Extrapolation{Intercept: math.Log(10)}, Time: cost.Extrapolation{Intercept: math.Log(3600)},
		Stage1: cost.Cost{Tok: 10, Time: time.Hour}})
	capsFile := filepath.Join(t.TempDir(), "caps.json")
	writeFile(t, capsFile, string(caps))
	pilot := t.TempDir()
	writeFile(t, filepath.Join(pilot, "gate.json"), `{"date":"2026-11-30","decision":"proceed to the main experiment","pairs":5}`)
	writeFile(t, filepath.Join(pilot, "done.txt"), "1 a attempt1\n")
	for _, g := range []string{"T", "C"} {
		writeFile(t, filepath.Join(pilot, "pair1", "attempt1", g, "testability.jsonl"),
			`{"reported_cost":1,"agent_wall_s":1800,"measure_wall_s":1800}`+"\n")
	}

	// execute
	out := runMain(t, "-calibration", cal, "-caps", capsFile, "-pilot", pilot)

	// assert: 20 dollars and 8 hours per measurement, not the pilot's mean
	// (DR-115, decision 1)
	if out["testability_cost_per_measurement"] != 20.0 || out["testability_hours_per_measurement"] != 8.0 {
		t.Errorf("want 20 dollars and 8 hours per measurement, got %v and %v",
			out["testability_cost_per_measurement"], out["testability_hours_per_measurement"])
	}
}
