// Package requirement decides what the subject's parser must do for an input
// at a given stage (formal-plan.md 1.4).
package requirement

// Element identifies a syntax element by the stage that introduces it (1..41).
type Element int

// Verdicts holds whether each oracle accepted the input.
type Verdicts struct {
	JSDoc   bool
	Closure bool
	JSDuck  bool
	TS      bool
}

// Mode is the optional second argument of parse (formal-plan.md 1.2, stage 42).
type Mode int

const (
	ModeNone Mode = iota
	ModeJSDoc
	ModeClosure
	ModeTS
)

// AcceptedBy reports whether the oracle corresponding to the mode accepted
// the input (formal-plan.md 1.3, o_mu).
func (v Verdicts) AcceptedBy(m Mode) bool {
	switch m {
	case ModeJSDoc:
		return v.JSDoc
	case ModeClosure:
		return v.Closure
	case ModeTS:
		return v.TS
	default:
		panic("requirement: AcceptedBy called with ModeNone")
	}
}

// Input is everything Decide needs to know about one input.
type Input struct {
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

// First stage of each dialect (formal-plan.md 1.2).
const (
	firstJSDocStage   = 1
	firstClosureStage = 20
	firstJSDuckStage  = 29
	firstTSStage      = 33
)

// AcceptedByActiveOracle reports whether an oracle active at the stage
// accepted the input (formal-plan.md 1.3, O_k).
func (v Verdicts) AcceptedByActiveOracle(stage int) bool {
	return (stage >= firstJSDocStage && v.JSDoc) ||
		(stage >= firstClosureStage && v.Closure) ||
		(stage >= firstJSDuckStage && v.JSDuck) ||
		(stage >= firstTSStage && v.TS)
}

// RejectedByAll reports whether all four oracles rejected the input
// (formal-plan.md 1.4, R).
func (v Verdicts) RejectedByAll() bool {
	return !v.JSDoc && !v.Closure && !v.JSDuck && !v.TS
}

// Introduced reports whether the element has been introduced by the stage
// (formal-plan.md 1.2, E_{<=k}).
func (e Element) Introduced(stage int) bool {
	return int(e) <= stage
}

// AllIntroduced reports whether every element has been introduced by the stage.
func AllIntroduced(use []Element, stage int) bool {
	for _, e := range use {
		if !e.Introduced(stage) {
			return false
		}
	}
	return true
}

// Stages that change behavior rather than add syntax (formal-plan.md 1.2).
const (
	ModeStage     = 42
	DeletionStage = 43
)

// SlashUnion is the JSDuck union separated by "/", deleted at DeletionStage.
const SlashUnion Element = 31

// Deleted reports whether the input uses an element deleted by the stage
// (formal-plan.md 1.4, D).
func Deleted(use []Element, stage int) bool {
	if stage < DeletionStage {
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
func Decide(in Input) Requirement {
	if in.Generated && Deleted(in.Use, in.Stage) {
		return Reject
	}
	if in.Mode != ModeNone && in.Generated && AllIntroduced(in.Use, in.Stage) {
		if in.Verdicts.AcceptedBy(in.Mode) {
			return Accept
		}
		return Reject
	}
	if in.Generated && AllIntroduced(in.Use, in.Stage) && in.Verdicts.AcceptedByActiveOracle(in.Stage) {
		return Accept
	}
	if in.Verdicts.RejectedByAll() {
		return Reject
	}
	return None
}
