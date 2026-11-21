// Package protocol decides the harness's next message at the end of a turn
// (formal-plan.md 1.9, appendix A.3).
package protocol

import "github.com/Kuniwak/tdd-expt/harness/stage"

// Result is the outcome of scoring the implementation at the end of a turn.
type Result struct {
	Passed bool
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
	if k == stage.Count {
		return Step{Stage: k, Done: true}
	}
	return Step{Message: stage.Request(tau, k+1), Stage: k + 1}
}
