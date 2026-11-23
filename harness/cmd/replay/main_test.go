package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/replay"
)

func TestRun_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: a record without its snapshots; the error must not show the
	// record's path, whose last element is the group (blinding, G42;
	// independent audit).
	rec := filepath.Join(t.TempDir(), "pair3", "attempt1", "C")

	// execute
	err := run(".", []string{rec})

	// assert
	if err == nil || strings.Contains(err.Error(), "/C") || !strings.Contains(err.Error(), "pair 3 attempt1") {
		t.Errorf("want an error naming pair 3 attempt1 only, got %v", err)
	}
}

func TestRedSummary_shouldCountTheWindowsWithAFailingTest(t *testing.T) {
	// setup: two test-first windows; a fails, b passes, c is not judged
	rec := t.TempDir()
	if err := os.WriteFile(filepath.Join(rec, "compliance-secondary.json"), []byte(`{"test_first_windows":[["a","b"],["c"]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	obs := []replay.Observation{
		{Commit: "a", Consistent: true, Tests: map[string]bool{"t1": false}},
		{Commit: "b", Consistent: true, Tests: map[string]bool{"t1": true}},
		{Commit: "c", Consistent: false, Tests: map[string]bool{"t1": false}},
	}

	// execute
	got := redSummary(rec, obs)

	// assert
	want := map[string]any{"test_first": 2, "observed": 1, "red": 1, "share": 1.0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestRedSummary_shouldBeNullWithoutTheWindows(t *testing.T) {
	// setup: no compliance-secondary.json, one with an error, one without
	// windows (written before they were)
	missing := t.TempDir()
	failed, old := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(failed, "compliance-secondary.json"), []byte(`{"error":"x"}`), 0o644)
	_ = os.WriteFile(filepath.Join(old, "compliance-secondary.json"), []byte(`{"kinds":{}}`), 0o644)

	// execute and assert
	for _, rec := range []string{missing, failed, old} {
		if got := redSummary(rec, nil); got != nil {
			t.Errorf("want nil, got %v", got)
		}
	}
}

func TestRedSummary_shouldGiveNoShareWithoutAnObservedWindow(t *testing.T) {
	// setup
	rec := t.TempDir()
	_ = os.WriteFile(filepath.Join(rec, "compliance-secondary.json"), []byte(`{"test_first_windows":[["a"]]}`), 0o644)

	// execute
	got := redSummary(rec, []replay.Observation{{Commit: "a", Consistent: true}})

	// assert: a snapshot without tests is not an observation
	if got["observed"] != 0 || got["share"] != nil {
		t.Errorf("got %v", got)
	}
}
