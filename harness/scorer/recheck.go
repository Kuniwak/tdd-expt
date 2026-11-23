package scorer

import "github.com/Kuniwak/tdd-expt/harness/protocol"

// Recheck calls parse on the counterexamples returned after the previous
// turn at the same stage, in order, and returns those still wrong to send
// again, or a pass when all are fixed or they have no input (DR-096: a
// person first checks whether what they reported was fixed). A rechecked
// input that now times out or makes parse uncallable ends the recheck and is
// sent alone, as it ends a scoring (formal-plan.md 1.6).
func Recheck(prev protocol.Result, call Call) (protocol.Result, error) {
	var again []protocol.Counterexample
	for _, p := range prev.Counterexamples() {
		ce, err := recheckOne(&p, call)
		if err != nil {
			return protocol.Result{}, err
		}
		if ce == nil {
			continue
		}
		if ce.Outcome == protocol.Timeout || ce.Outcome == protocol.Uncallable {
			return protocol.Result{Counterexample: ce}, nil
		}
		again = append(again, *ce)
	}
	return protocol.Several(again), nil
}

// recheckOne rechecks one counterexample: it returns the counterexample to
// send again, or nil when it is fixed or has no input.
func recheckOne(prev *protocol.Counterexample, call Call) (*protocol.Counterexample, error) {
	if prev == nil || prev.Outcome == protocol.Uncallable {
		return nil, nil
	}
	r, err := call(prev.Input, prev.Mode)
	if err != nil {
		return nil, err
	}
	switch r.Outcome {
	case Uncallable:
		return &protocol.Counterexample{Outcome: protocol.Uncallable, Error: r.Error}, nil
	case TimedOut:
		if prev.Outcome == protocol.Timeout {
			return prev, nil
		}
		return &protocol.Counterexample{Outcome: protocol.Timeout, Input: prev.Input, Mode: prev.Mode}, nil
	}
	switch {
	case prev.Outcome == protocol.AcceptRejected && r.Outcome == Rejected,
		prev.Outcome == protocol.RejectAccepted && r.Outcome == Accepted:
		return prev, nil
	}
	return nil, nil
}
