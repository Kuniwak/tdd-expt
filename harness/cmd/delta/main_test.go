package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
)

func TestReadTrials_shouldNameAMissingResultWithoutItsGroup(t *testing.T) {
	// setup: only the T trial of pair 5 has compliance.json; the error must
	// not show the record's path, whose last element is the group
	// (blinding, G42; independent audit).
	runs := t.TempDir()
	rec := filepath.Join(runs, "pair5", "attempt2", "T")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "compliance.json"), []byte(`{"did_tdd_plus":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := readTrials(runs, []dataset.Accepted{{Pair: "5", Type: "a", Attempt: "attempt2"}})

	// assert
	if err == nil || strings.Contains(err.Error(), "/C") || !strings.Contains(err.Error(), "pair 5 attempt2") {
		t.Errorf("want an error naming pair 5 attempt2 only, got %v", err)
	}
}

func TestReport_shouldShowAnUndefinedPhiAndExtendAfterFivePairs(t *testing.T) {
	// setup: every C trial is unjudgeable (DR-110, G77 1 (c))
	gate := compliance.ComputeGate([]compliance.TrialResult{{Group: "T", DidTDDPlus: true}, {Group: "C", Unjudgeable: true}})
	var out strings.Builder

	// execute
	report(&out, gate, false)

	// assert
	got := out.String()
	for _, want := range []string{
		"rho+: phi_T 1.00, phi_C undefined, Delta undefined\n",
		"rho-: phi_T 0.00, phi_C undefined, Delta undefined\n",
		"note: every trial of a group is unjudgeable, so its phi is undefined (DR-110): extend to ten pairs\n",
		"decision: " + string(compliance.Extend) + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "owner") || strings.Contains(got, "undecidable") {
		t.Errorf("want no referral to the owner, got\n%s", got)
	}
}

func TestReport_shouldNotProceedWhenAPhiIsStillUndefinedAfterTenPairs(t *testing.T) {
	// setup: every T trial is unjudgeable after ten pairs (DR-110, G77 1 (c))
	gate := compliance.ComputeGate([]compliance.TrialResult{{Group: "T", Unjudgeable: true}, {Group: "C", DidTDDMinus: true}})
	var out strings.Builder

	// execute
	report(&out, gate, true)

	// assert
	got := out.String()
	for _, want := range []string{
		"rho-: phi_T undefined, phi_C 1.00, Delta undefined\n",
		"note: every trial of a group is unjudgeable, so its phi is undefined (DR-110): do not proceed\n",
		"decision: " + string(compliance.Stop) + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}
}

func TestReport_shouldShowTheRatesWhenBothPhisAreDefined(t *testing.T) {
	// setup
	gate := compliance.ComputeGate([]compliance.TrialResult{{Group: "T", DidTDDPlus: true}, {Group: "C"}})
	var out strings.Builder

	// execute
	report(&out, gate, true)

	// assert
	got := out.String()
	if !strings.Contains(got, "rho+: phi_T 1.00, phi_C 0.00, Delta 1.00\n") || strings.Contains(got, "undefined") {
		t.Errorf("got\n%s", got)
	}
}

func TestRecordDecision_shouldWriteTheDateOfAFinalDecisionOnce(t *testing.T) {
	// setup
	runs := t.TempDir()
	day1 := time.Date(2026, 12, 1, 23, 0, 0, 0, time.Local)
	day2 := day1.Add(48 * time.Hour)

	// execute: the decision, then the same command again two days later
	note1, err1 := recordDecision(runs, compliance.Proceed, true, day1)
	note2, err2 := recordDecision(runs, compliance.Proceed, true, day2)

	// assert: the first date is kept, so that the start of the main
	// experiment, the day after it, cannot be chosen (DR-110 addendum 1)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	b, err := os.ReadFile(filepath.Join(runs, compliance.GateFile))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"date":"2026-12-01","decision":"proceed to the main experiment","pairs":10}` + "\n"
	if string(b) != want {
		t.Errorf("want %s, got %s", want, b)
	}
	if !strings.Contains(note1, "2026-12-01") || !strings.Contains(note2, "kept") || !strings.Contains(note2, "2026-12-01") {
		t.Errorf("want notes of the recorded date, got %q and %q", note1, note2)
	}
}

func TestRecordDecision_shouldNotRecordAnExtension(t *testing.T) {
	runs := t.TempDir()
	note, err := recordDecision(runs, compliance.Extend, false, time.Now())
	if err != nil || note != "" {
		t.Errorf("want nothing for an extension, got %q, %v", note, err)
	}
	if _, err := os.Stat(filepath.Join(runs, compliance.GateFile)); !os.IsNotExist(err) {
		t.Errorf("want no %s after an extension, got %v", compliance.GateFile, err)
	}
}

func TestRecordDecision_shouldRecordAStopWithFivePairs(t *testing.T) {
	runs := t.TempDir()
	if _, err := recordDecision(runs, compliance.Stop, false, time.Date(2026, 12, 2, 1, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(runs, compliance.GateFile))
	if want := `{"date":"2026-12-02","decision":"do not proceed","pairs":5}` + "\n"; string(b) != want {
		t.Errorf("want %s, got %s", want, b)
	}
}

func TestRecordDecision_shouldFailOnAMalformedRecord(t *testing.T) {
	runs := t.TempDir()
	if err := os.WriteFile(filepath.Join(runs, compliance.GateFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := recordDecision(runs, compliance.Proceed, false, time.Now()); err == nil {
		t.Error("want an error for a malformed record")
	}
}

func TestReportMain_shouldShowTheRatesWithoutAPilotDecision(t *testing.T) {
	// setup: three trials a group, one T trial unjudgeable
	gate := compliance.ComputeGate([]compliance.TrialResult{
		{Group: "T", DidTDDPlus: true, DidTDDMinus: true}, {Group: "T", DidTDDPlus: true}, {Group: "T", Unjudgeable: true},
		{Group: "C"}, {Group: "C"}, {Group: "C"},
	})
	var out strings.Builder

	// execute
	reportMain(&out, gate, 3)

	// assert
	got := out.String()
	for _, want := range []string{
		"pairs 3\n", "judged T 2, C 3; unjudgeable T 1, C 0\n",
		"rho+: phi_T 1.00, phi_C 0.00, Delta 1.00\n", "rho-: phi_T 0.50, phi_C 0.00, Delta 0.50\n",
		"note: phi_T is at most 0.5",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "decision") || strings.Contains(got, "proceed") || strings.Contains(got, "extend") {
		t.Errorf("want no pilot decision, got\n%s", got)
	}
}

func TestReportMain_shouldNotNoteAMajorityOrAnUndefinedPhi(t *testing.T) {
	for _, trials := range [][]compliance.TrialResult{
		{{Group: "T", DidTDDPlus: true, DidTDDMinus: true}, {Group: "C"}},
		{{Group: "T", Unjudgeable: true}, {Group: "C"}},
	} {
		var out strings.Builder
		reportMain(&out, compliance.ComputeGate(trials), 1)
		if strings.Contains(out.String(), "at most 0.5") {
			t.Errorf("want no note, got\n%s", out.String())
		}
	}
}
