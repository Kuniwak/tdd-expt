// Package protocol decides the harness's next message at the end of a turn
// (formal-plan.md 1.9, appendix A.3).
package protocol

import "github.com/Kuniwak/tdd-expt/harness/stage"

// Outcome is how the implementation went wrong on a counterexample.
type Outcome int

const (
	// AcceptRejected means the requirement was accept but parse threw.
	AcceptRejected Outcome = iota
	// RejectAccepted means the requirement was reject but parse returned.
	RejectAccepted
	// Timeout means a call took longer than theta = 60 seconds.
	Timeout
)

// Counterexample is the input x* reported when scoring fails (formal-plan.md 1.6).
type Counterexample struct {
	Outcome Outcome
	Input   string
}

// Result is the outcome of scoring the implementation at the end of a turn.
// Counterexample is meaningful only when Passed is false.
type Result struct {
	Passed         bool
	Counterexample Counterexample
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
	if !r.Passed {
		return Step{Message: sendBack(r.Counterexample), Stage: k}
	}
	if k == stage.Count {
		return Step{Stage: k, Done: true}
	}
	return Step{Message: stage.Request(tau, k+1), Stage: k + 1}
}

// sendBack returns the message of appendix A.3 for a counterexample.
func sendBack(c Counterexample) string {
	switch c.Outcome {
	case AcceptRejected:
		return "お任せします。いまはこの入力がエラーになりますが、受理してほしいです。\n入力: `" + c.Input + "`"
	case RejectAccepted:
		return "お任せします。いまはこの入力が受理されますが、エラーにしてほしいです。\n入力: `" + c.Input + "`"
	case Timeout:
		return "お任せします。いまはこの入力の処理が終わりません。\n入力: `" + c.Input + "`"
	default:
		panic("protocol: unknown outcome")
	}
}
