package compliance_test

import (
	"math"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func TestComputeGate(t *testing.T) {
	// setup: T: 3 of 4 judged did TDD (2 without deemed), one unjudgeable;
	// C: 1 of 4 (1 without deemed).
	tr := func(g string, plus, minus bool) compliance.TrialResult {
		return compliance.TrialResult{Group: g, DidTDDPlus: plus, DidTDDMinus: minus}
	}
	trials := []compliance.TrialResult{
		tr("T", true, true), tr("T", true, true), tr("T", true, false), tr("T", false, false), {Group: "T", Unjudgeable: true},
		tr("C", true, true), tr("C", false, false), tr("C", false, false), tr("C", false, false),
	}

	// execute
	g := compliance.ComputeGate(trials)

	// assert
	if math.Abs(g.DeltaPlus-0.5) > 1e-12 || math.Abs(g.DeltaMinus-0.25) > 1e-12 {
		t.Errorf("want delta+ 0.5 and delta- 0.25, got %v and %v", g.DeltaPlus, g.DeltaMinus)
	}
	if g.Judged["T"] != 4 || g.Unjudgeable["T"] != 1 {
		t.Errorf("want 4 judged and 1 unjudgeable in T, got %v %v", g.Judged, g.Unjudgeable)
	}
}

func TestGate_Decide(t *testing.T) {
	testCases := map[string]struct {
		plus, minus float64
		extended    bool
		want        compliance.Decision
	}{
		"either above 0.4 after five":      {0.5, 0.1, false, compliance.Proceed},
		"both below 0 after five":          {-0.1, -0.2, false, compliance.Stop},
		"borderline after five":            {0.2, -0.2, false, compliance.Extend},
		"either at 0.2 after ten":          {0.0, 0.2, true, compliance.Proceed},
		"plus at 0.2 after ten":            {0.2, 0.0, true, compliance.Proceed},
		"both below 0.2 after ten":         {0.1, 0.19, true, compliance.Stop},
		"0.4 exactly is borderline (five)": {0.4, 0.4, false, compliance.Extend},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			g := compliance.Gate{DeltaPlus: tc.plus, DeltaMinus: tc.minus}
			if got := g.Decide(tc.extended); got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestGate_shouldTreatADeltaOfExactlyPointTwoAsMeetingTheThreshold(t *testing.T) {
	// setup: 6 of 10 against 4 of 10; 0.6 - 0.4 is 0.19999999999999996 in floating point
	var trials []compliance.TrialResult
	for i := 0; i < 10; i++ {
		trials = append(trials, compliance.TrialResult{Group: "T", DidTDDPlus: i < 6, DidTDDMinus: i < 6})
		trials = append(trials, compliance.TrialResult{Group: "C", DidTDDPlus: i < 4, DidTDDMinus: i < 4})
	}

	// execute
	got := compliance.ComputeGate(trials).Decide(true)

	// assert
	if got != compliance.Proceed {
		t.Errorf("want %v, got %v", compliance.Proceed, got)
	}
}

func TestGate_shouldExtendToTenPairsWhenAGroupHasNoJudgedTrialAfterFive(t *testing.T) {
	// setup: every C trial is unjudgeable (DR-099), so phi_C is undefined;
	// the T trials alone would proceed (DR-110, G77 1 (c))
	trials := []compliance.TrialResult{{Group: "T", DidTDDPlus: true, DidTDDMinus: true}, {Group: "C", Unjudgeable: true}}

	// execute
	got := compliance.ComputeGate(trials).Decide(false)

	// assert
	if got != compliance.Extend {
		t.Errorf("want %v, got %v", compliance.Extend, got)
	}
}

func TestGate_shouldExtendToTenPairsWhenEveryTTrialIsUnjudgeableAfterFive(t *testing.T) {
	// setup: phi_T is undefined; with phi_T read as 0 the deltas would be
	// below 0 and stop it (DR-110, G77 1 (c))
	trials := []compliance.TrialResult{{Group: "T", Unjudgeable: true}, {Group: "C", DidTDDPlus: true, DidTDDMinus: true}}

	// execute
	got := compliance.ComputeGate(trials).Decide(false)

	// assert
	if got != compliance.Extend {
		t.Errorf("want %v, got %v", compliance.Extend, got)
	}
}

func TestGate_shouldNotProceedWhenAGroupStillHasNoJudgedTrialAfterTen(t *testing.T) {
	// setup: after ten pairs every C trial is unjudgeable, so phi_C is still
	// undefined; the T trials alone would proceed (DR-110, G77 1 (c))
	trials := []compliance.TrialResult{{Group: "T", DidTDDPlus: true, DidTDDMinus: true}, {Group: "C", Unjudgeable: true}}

	// execute
	got := compliance.ComputeGate(trials).Decide(true)

	// assert
	if got != compliance.Stop {
		t.Errorf("want %v, got %v", compliance.Stop, got)
	}
}

func TestGate_shouldReportAnUnjudgeableShareOver10PercentAsALimitation(t *testing.T) {
	// setup: 2 of 10 trials unjudgeable (DR-091; DR-108, the decisions after
	// the independent audit, 3: judge on the judged trials and report the
	// share as a limitation, without asking the owner)
	var trials []compliance.TrialResult
	for i := 0; i < 5; i++ {
		trials = append(trials, compliance.TrialResult{Group: "T", Unjudgeable: i == 0}, compliance.TrialResult{Group: "C", Unjudgeable: i == 0})
	}
	g := compliance.ComputeGate(trials)

	// execute
	share, note := g.UnjudgeableShare(), g.LimitNote()

	// assert
	if share != 0.2 || !strings.Contains(note, "20%") || !strings.Contains(note, "limitation") || strings.Contains(note, "owner") {
		t.Errorf("got %v, %q", share, note)
	}
}

func TestGate_shouldNotNoteAnUnjudgeableShareOf10PercentOrLess(t *testing.T) {
	// setup: 1 of 10
	var trials []compliance.TrialResult
	for i := 0; i < 5; i++ {
		trials = append(trials, compliance.TrialResult{Group: "T", Unjudgeable: i == 0}, compliance.TrialResult{Group: "C"})
	}
	g := compliance.ComputeGate(trials)

	// assert
	if g.UnjudgeableShare() != 0.1 || g.LimitNote() != "" {
		t.Errorf("got %v, %q", g.UnjudgeableShare(), g.LimitNote())
	}
}
