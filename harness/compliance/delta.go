package compliance

import "fmt"

// TrialResult is what the gate needs from one trial's compliance.json.
type TrialResult struct {
	Group       string // "T" or "C"
	Unjudgeable bool
	DidTDDPlus  bool
	DidTDDMinus bool
}

// Gate is the TDD rates and deltas of the pilot (formal-plan.md 1.12, 2.5).
type Gate struct {
	PhiTPlus, PhiCPlus, DeltaPlus    float64
	PhiTMinus, PhiCMinus, DeltaMinus float64
	// Judged and Unjudgeable count trials per group (DR-099).
	Judged, Unjudgeable map[string]int
}

// ComputeGate computes phi and Delta with rho+ and rho-, leaving
// unjudgeable trials out of the denominators (DR-099).
func ComputeGate(trials []TrialResult) Gate {
	g := Gate{Judged: map[string]int{}, Unjudgeable: map[string]int{}}
	plus, minus := map[string]int{}, map[string]int{}
	for _, t := range trials {
		if t.Unjudgeable {
			g.Unjudgeable[t.Group]++
			continue
		}
		g.Judged[t.Group]++
		if t.DidTDDPlus {
			plus[t.Group]++
		}
		if t.DidTDDMinus {
			minus[t.Group]++
		}
	}
	rate := func(n map[string]int, grp string) float64 {
		if g.Judged[grp] == 0 {
			return 0
		}
		return float64(n[grp]) / float64(g.Judged[grp])
	}
	g.PhiTPlus, g.PhiCPlus = rate(plus, "T"), rate(plus, "C")
	g.PhiTMinus, g.PhiCMinus = rate(minus, "T"), rate(minus, "C")
	g.DeltaPlus, g.DeltaMinus = g.PhiTPlus-g.PhiCPlus, g.PhiTMinus-g.PhiCMinus
	return g
}

// Decision is the pilot's decision after the first five or ten pairs.
type Decision string

const (
	Proceed Decision = "proceed to the main experiment"
	Stop    Decision = "do not proceed"
	Extend  Decision = "add pairs until ten are accepted"
)

// Decide applies formal-plan.md 2.5 with DR-097 (either delta suffices) and,
// after five pairs, the extension rule of DR-082 applied to both deltas
// (assumptions-goal2.md G21). When every trial of a group is unjudgeable,
// its phi is undefined: after five pairs the pilot extends to ten, and
// after ten it does not proceed (DR-110, G77 1 (c)).
func (g Gate) Decide(extended bool) Decision {
	// Deltas are differences of fractions of at most ten trials; compare
	// with a tolerance so that 6/10 - 4/10 counts as 0.2.
	const eps = 1e-9
	if !g.Defined() {
		if extended {
			return Stop
		}
		return Extend
	}
	if extended {
		if g.DeltaPlus >= 0.2-eps || g.DeltaMinus >= 0.2-eps {
			return Proceed
		}
		return Stop
	}
	switch {
	case g.DeltaPlus > 0.4+eps || g.DeltaMinus > 0.4+eps:
		return Proceed
	case g.DeltaPlus < -eps && g.DeltaMinus < -eps:
		return Stop
	}
	return Extend
}

// Defined reports whether both phis are defined, that is, whether each
// group has a judged trial. A Gate without counts is taken as defined.
func (g Gate) Defined() bool {
	return g.Judged == nil || (g.Judged["T"] > 0 && g.Judged["C"] > 0)
}

// UnjudgeableShare is the share of unjudgeable trials (DR-099) among the
// trials of the pairs the decision uses (DR-091, assumption G38).
func (g Gate) UnjudgeableShare() float64 {
	n, u := 0, 0
	for _, grp := range []string{"T", "C"} {
		n += g.Judged[grp] + g.Unjudgeable[grp]
		u += g.Unjudgeable[grp]
	}
	if n == 0 {
		return 0
	}
	return float64(u) / float64(n)
}

// LimitNote is the note on an unjudgeable share over the 10% of DR-091, or
// "". The decision stands on the judged trials and the share is reported as
// a limitation (DR-108, the decisions after the independent audit, 3).
func (g Gate) LimitNote() string {
	const eps = 1e-9
	if g.UnjudgeableShare() <= 0.1+eps {
		return ""
	}
	return fmt.Sprintf("unjudgeable share %.0f%% is over 10%% (DR-091): the decision stands on the judged trials; report the share as a limitation", 100*g.UnjudgeableShare())
}

// GateFile is the file of a runs directory of the pilot that records the
// pilot's final decision and its date (GateRecord). cmd/delta writes it
// once; cmd/paircount takes the main experiment's start, the day after the
// date, from it (DR-110 addendum 1).
const GateFile = "gate.json"

// GateRecord is the content of GateFile.
type GateRecord struct {
	// Date is the local date of the decision, YYYY-MM-DD.
	Date     string   `json:"date"`
	Decision Decision `json:"decision"`
	// Pairs is the number of pairs the decision was made on: 5 or 10.
	Pairs int `json:"pairs"`
}
