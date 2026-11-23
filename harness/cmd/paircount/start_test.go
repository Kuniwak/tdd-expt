package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func writeGate(t *testing.T, s string) string {
	t.Helper()
	pilot := t.TempDir()
	if err := os.WriteFile(filepath.Join(pilot, compliance.GateFile), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return pilot
}

func TestStartFromGate_shouldBeTheDayAfterThePilotsDecision(t *testing.T) {
	// setup: cmd/delta decided on 2026-11-30 (DR-110 addendum 1)
	pilot := writeGate(t, `{"date":"2026-11-30","decision":"proceed to the main experiment","pairs":5}`)

	// execute
	got, err := startFromGate(pilot)

	// assert
	if err != nil || got != "2026-12-01" {
		t.Errorf("want 2026-12-01, got %q, %v", got, err)
	}
}

func TestStartFromGate_shouldRefuseWithoutADecisionToProceed(t *testing.T) {
	cases := map[string]string{
		"do not proceed": `{"date":"2026-11-30","decision":"do not proceed","pairs":10}`,
		"malformed":      `{`,
		"bad date":       `{"date":"30 Nov","decision":"proceed to the main experiment","pairs":5}`,
	}
	for name, s := range cases {
		if _, err := startFromGate(writeGate(t, s)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := startFromGate(t.TempDir()); err == nil || !strings.Contains(err.Error(), "cmd/delta") {
		t.Errorf("no gate.json: want an error pointing to cmd/delta, got %v", err)
	}
}

func TestDeviations_shouldNameEveryValueOtherThanTheFixedOnes(t *testing.T) {
	// setup: the values of the fixed command (DR-110 addendum 1), passed
	// explicitly, and two others
	same := map[string]string{"start": "2026-12-01", "deadline": "2026-12-21", "f-days": "3", "five-hour-window": "false", "window-scale": "2"}
	other := map[string]string{"start": "2026-12-03", "window-scale": "1", "resets": "0", "pilot": "../runs/pilot"}

	// execute
	none := deviations(same, "2026-12-01")
	got := deviations(other, "2026-12-01")

	// assert: -resets and the paths are facts, not choices
	if len(none) != 0 {
		t.Errorf("want no deviation for the fixed values, got %v", none)
	}
	want := []string{"-start 2026-12-03 (fixed: 2026-12-01)", "-window-scale 1 (fixed: 2)"}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestDeviations_shouldTakeEquivalentNumbersAsTheSame(t *testing.T) {
	if got := deviations(map[string]string{"f-days": "3.0", "window-scale": "2.00", "five-hour-window": "0"}, "2026-12-01"); len(got) != 0 {
		t.Errorf("want none, got %v", got)
	}
}
