// Package requirement decides what the subject's parser must do for an input
// at a given stage (formal-plan.md 1.4).
package requirement

import (
	"slices"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Element identifies a syntax element by the stage that introduces it (1..41).
type Element int

// Verdicts holds whether the oracle of each dialect accepted the input.
type Verdicts [len(stage.Dialects)]bool

// Mode is the optional second argument of parse (formal-plan.md 1.2, stage 42).
type Mode int

const (
	ModeNone Mode = iota
	ModeJSDoc
	ModeClosure
	ModeTS
)

// Argument returns the string passed as the second argument of parse
// (formal-plan.md 1.2, stage 42).
func (m Mode) Argument() string {
	switch m {
	case ModeJSDoc:
		return "jsdoc"
	case ModeClosure:
		return "closure"
	case ModeTS:
		return "typescript"
	default:
		panic("requirement: Argument called with ModeNone")
	}
}

// Modes returns the modes of the plan's mode stage: those of the dialects
// whose stages the plan runs (formal-plan.md 1.2, 3.4).
func Modes(p stage.Plan) []Mode {
	var out []Mode
	for _, m := range []Mode{ModeJSDoc, ModeClosure, ModeTS} {
		if slices.Contains(p.Dialects(), m.Dialect()) {
			out = append(out, m)
		}
	}
	return out
}

// AcceptedBy reports whether the oracle corresponding to the mode accepted
// the input (formal-plan.md 1.3, o_mu).
func (v Verdicts) AcceptedBy(m Mode) bool {
	return v[m.Dialect()]
}

// Dialect returns the dialect whose oracle o_mu decides calls in the mode.
func (m Mode) Dialect() stage.Dialect {
	switch m {
	case ModeJSDoc:
		return stage.JSDoc
	case ModeClosure:
		return stage.Closure
	case ModeTS:
		return stage.TypeScript
	default:
		panic("requirement: Dialect called with ModeNone")
	}
}

// Input is everything Decide needs to know about one input.
type Input struct {
	// Plan is the plan of stages the input is decided in; the zero value
	// is stage.Full.
	Plan      stage.Plan
	Stage     int
	Mode      Mode
	Generated bool
	Use       []Element
	Verdicts  Verdicts
}

// Requirement is what the parser must do for an input.
type Requirement int

const (
	None Requirement = iota
	Accept
	Reject
)

// AcceptedByActiveOracle reports whether an oracle active at the stage
// accepted the input (formal-plan.md 1.3, O_k).
func (v Verdicts) AcceptedByActiveOracle(k int) bool {
	return v.AcceptedByActiveOracleIn(stage.Full, k)
}

// AcceptedByActiveOracleIn reports whether an oracle active at stage k of the
// plan accepted the input: at the mode and deletion stages, the oracles of
// the plan's last syntax stage (formal-plan.md 1.3, 3.4).
func (v Verdicts) AcceptedByActiveOracleIn(p stage.Plan, k int) bool {
	for _, d := range stage.Dialects {
		if v[d] && d.Active(p.Syntax(k)) {
			return true
		}
	}
	return false
}

// RejectedByAll reports whether all four oracles rejected the input
// (formal-plan.md 1.4, R).
func (v Verdicts) RejectedByAll() bool {
	return v == Verdicts{}
}

// Introduced reports whether the element has been introduced by the stage
// and not deleted since (formal-plan.md 1.2, E_{<=k}).
func (e Element) Introduced(k int) bool {
	return e.IntroducedIn(stage.Full, k)
}

// IntroducedIn reports whether the element has been introduced by stage k of
// the plan and not deleted since: the elements of the plan's syntax stages
// up to k (formal-plan.md 1.2, 3.4).
func (e Element) IntroducedIn(p stage.Plan, k int) bool {
	if k >= stage.Deletion && e == SlashUnion {
		return false
	}
	return int(e) <= p.Syntax(k)
}

// AllIntroduced reports whether every element has been introduced by the stage.
func AllIntroduced(use []Element, k int) bool {
	return AllIntroducedIn(stage.Full, use, k)
}

// AllIntroducedIn reports whether every element has been introduced by stage
// k of the plan.
func AllIntroducedIn(p stage.Plan, use []Element, k int) bool {
	for _, e := range use {
		if !e.IntroducedIn(p, k) {
			return false
		}
	}
	return true
}

// SlashUnion is the JSDuck union separated by "/", deleted at stage.Deletion.
const SlashUnion = Element(stage.DeletedSyntax)

// Deleted reports whether the input uses an element deleted by the stage
// (formal-plan.md 1.4, D).
func Deleted(use []Element, k int) bool {
	if k < stage.Deletion {
		return false
	}
	for _, e := range use {
		if e == SlashUnion {
			return true
		}
	}
	return false
}

// Decide returns the requirement for the input.
// It panics outside the domain of Req_k and Req^mu_k: a stage outside
// the plan, a mode before stage.Mode, or a mode the plan does not have.
func Decide(in Input) Requirement {
	if !in.Plan.Contains(in.Stage) {
		panic("requirement: Decide called with a stage out of range")
	}
	if in.Mode != ModeNone && in.Stage < stage.Mode {
		panic("requirement: Decide called with a mode before the mode stage")
	}
	if in.Mode != ModeNone && !slices.Contains(Modes(in.Plan), in.Mode) {
		panic("requirement: Decide called with a mode the plan does not have")
	}
	if in.Generated && Deleted(in.Use, in.Stage) {
		return Reject
	}
	if in.Mode != ModeNone && in.Generated && AllIntroducedIn(in.Plan, in.Use, in.Stage) {
		if in.Verdicts.AcceptedBy(in.Mode) {
			return Accept
		}
		return Reject
	}
	if in.Generated && AllIntroducedIn(in.Plan, in.Use, in.Stage) && in.Verdicts.AcceptedByActiveOracleIn(in.Plan, in.Stage) {
		return Accept
	}
	if in.Verdicts.RejectedByAll() {
		return Reject
	}
	return None
}
