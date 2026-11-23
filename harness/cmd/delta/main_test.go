package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
