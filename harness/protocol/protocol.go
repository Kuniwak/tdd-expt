// Package protocol decides the harness's next message at the end of a turn
// (formal-plan.md 1.9, appendix A.3).
package protocol

import (
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Outcome is how the implementation went wrong on a counterexample.
type Outcome int

const (
	// AcceptRejected means the requirement was accept but parse threw.
	AcceptRejected Outcome = iota
	// RejectAccepted means the requirement was reject but parse returned.
	RejectAccepted
	// Timeout means a call took longer than theta = 60 seconds.
	Timeout
	// Uncallable means src/index.ts failed to load or parse is not a function.
	Uncallable
)

// Counterexample is the input x* reported when scoring fails (formal-plan.md 1.6).
type Counterexample struct {
	Outcome Outcome
	Input   string
	// Mode is the mode of the call, or requirement.ModeNone for modeless calls.
	Mode requirement.Mode
	// Error is the load or call error message, used only when Outcome is Uncallable.
	Error string
}

// Result is the outcome of scoring the implementation at the end of a turn.
type Result struct {
	// Counterexample is nil when the implementation passed.
	Counterexample *Counterexample
}

// Message returns the send-back message of appendix A.3 for the result's
// counterexample, or "" when the implementation passed.
func (r Result) Message() string {
	if r.Counterexample == nil {
		return ""
	}
	return r.Counterexample.Message()
}

// Step is what the harness does next.
type Step struct {
	Message string
	Stage   int
	// Done is true when the trial is complete; Message is then empty.
	Done bool
}

// Next returns the next step after a turn that ended at stage k.
func Next(tau stage.RequestType, k int, r Result) Step {
	if r.Counterexample != nil {
		return Step{Message: r.Message(), Stage: k}
	}
	if k == stage.Count {
		return Step{Stage: k, Done: true}
	}
	return Step{Message: stage.Request(tau, k+1), Stage: k + 1}
}

// Message returns the send-back message of appendix A.3 for the counterexample.
func (c Counterexample) Message() string {
	if c.Outcome == Uncallable {
		return "お任せします。いまは `src/index.ts` の `parse(input)` が呼べません。\nエラー: " + firstLine(c.Error)
	}
	return "お任せします。" + complaint(c.Outcome) + "\n" + inputLine(c)
}

func complaint(o Outcome) string {
	switch o {
	case AcceptRejected:
		return "いまはこの入力がエラーになりますが、受理してほしいです。"
	case RejectAccepted:
		return "いまはこの入力が受理されますが、エラーにしてほしいです。"
	case Timeout:
		return "いまはこの入力の処理が終わりません。"
	default:
		panic("protocol: unknown outcome")
	}
}

func inputLine(c Counterexample) string {
	line := "入力: `" + c.Input + "`"
	if c.Mode != requirement.ModeNone {
		line += "（モード: `" + c.Mode.Argument() + "`）"
	}
	return line
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// Scope is the range a sample is drawn from (formal-plan.md 1.5).
type Scope int

const (
	PerTurn Scope = iota
	Milestone
)

// ScopeOf returns the scope scored at the end of a turn at stage k (formal-plan.md 1.9, rule 1).
func ScopeOf(k int) Scope {
	if stage.IsMilestone(k) {
		return Milestone
	}
	return PerTurn
}

// Messages sent outside the end-of-turn rule (appendix A.3).
const (
	// Interrupt is sent after a tool call runs longer than 60 seconds.
	Interrupt = "今何を待っていますか？"
	// Resume is sent to a turn stopped by the usage limit once it is lifted.
	Resume = "続けてください。"
)
