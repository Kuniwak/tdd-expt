package scorer

import "github.com/Kuniwak/tdd-expt/harness/protocol"

// Recheck calls parse on the counterexample returned after the previous turn
// at the same stage and returns the counterexample to send again if it is
// still wrong, or nil when it is fixed or has no input (DR-096: a person
// first checks whether what they reported was fixed). A rechecked input that
// now times out or makes parse uncallable is reported as such.
func Recheck(prev *protocol.Counterexample, call Call) (*protocol.Counterexample, error) {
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
