package scorer

import (
	"math/rand/v2"
	"slices"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Record is one call made while scoring.
type Record struct {
	Case   sample.Case
	Result Result
}

// Judge returns the verdicts of the four oracles on an input.
type Judge func(input string) (requirement.Verdicts, error)

// Score calls parse on the cases in order (formal-plan.md 1.6). It stops at
// the first call that times out or cannot be made, which becomes the
// counterexample. Otherwise, if some calls were wrong, it takes the wrong
// input with the fewest characters (then lexicographically first) and shrinks
// it to a locally minimal counterexample that keeps the requirement and, in
// the per-turn scope, the stage's element. It returns the protocol result and
// the records of the sample's calls (not the shrinking calls).
func Score(cases []sample.Case, k int, scope protocol.Scope, pick *rand.Rand, call Call, judge Judge) (protocol.Result, []Record, error) {
	var records []Record
	var wrong []sample.Case
	for _, c := range cases {
		r, err := call(c.Input, c.Mode)
		if err != nil {
			return protocol.Result{}, records, err
		}
		records = append(records, Record{Case: c, Result: r})
		switch r.Outcome {
		case Uncallable:
			return protocol.Result{Counterexample: &protocol.Counterexample{Outcome: protocol.Uncallable, Error: r.Error}}, records, nil
		case TimedOut:
			return protocol.Result{Counterexample: &protocol.Counterexample{Outcome: protocol.Timeout, Input: c.Input, Mode: c.Mode}}, records, nil
		}
		if !correct(c.Want, r.Outcome) {
			wrong = append(wrong, c)
		}
	}
	if len(wrong) == 0 {
		return protocol.Result{}, records, nil
	}
	first := slices.MinFunc(wrong, func(a, b sample.Case) int {
		if la, lb := len([]rune(a.Input)), len([]rune(b.Input)); la != lb {
			return la - lb
		}
		return compareStrings(a.Input, b.Input)
	})
	ce, err := shrink(first, k, scope, call, judge)
	if err != nil {
		return protocol.Result{}, records, err
	}
	return protocol.Result{Counterexample: ce}, records, nil
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// correct reports whether the outcome meets the requirement; none is always met.
func correct(want requirement.Requirement, got Outcome) bool {
	switch want {
	case requirement.Accept:
		return got == Accepted
	case requirement.Reject:
		return got == Rejected
	}
	return true
}

// shrink shrinks a wrong case and returns its counterexample. Shrinking
// errors (oracle or scoring failures) abort it.
func shrink(c sample.Case, k int, scope protocol.Scope, call Call, judge Judge) (*protocol.Counterexample, error) {
	var failure error
	stillWrong := func(input string, want requirement.Requirement) bool {
		r, err := call(input, c.Mode)
		if err != nil {
			failure = err
			return false
		}
		return r.Outcome != Uncallable && !correct(want, r.Outcome)
	}
	var input string
	if c.Tree != nil {
		t := generator.ShrinkTree(c.Tree, c.Style, func(t *generator.Node) bool {
			if failure != nil {
				return false
			}
			use := t.Use()
			if scope == protocol.PerTurn && k <= stage.LastSyntax && !slices.Contains(use, requirement.Element(k)) {
				return false
			}
			in := t.Print(c.Style)
			v, err := judge(in)
			if err != nil {
				failure = err
				return false
			}
			if requirement.Decide(requirement.Input{Stage: k, Mode: c.Mode, Generated: true, Use: use, Verdicts: v}) != c.Want {
				return false
			}
			return stillWrong(in, c.Want)
		})
		input = t.Print(c.Style)
	} else {
		input = generator.ShrinkString(c.Input, func(s string) bool {
			if failure != nil {
				return false
			}
			v, err := judge(s)
			if err != nil {
				failure = err
				return false
			}
			return v.RejectedByAll() && stillWrong(s, requirement.Reject)
		})
	}
	if failure != nil {
		return nil, failure
	}
	r, err := call(input, c.Mode)
	if err != nil {
		return nil, err
	}
	ce := &protocol.Counterexample{Input: input, Mode: c.Mode}
	switch {
	case r.Outcome == TimedOut:
		ce.Outcome = protocol.Timeout
	case c.Want == requirement.Accept:
		ce.Outcome = protocol.AcceptRejected
	default:
		ce.Outcome = protocol.RejectAccepted
	}
	return ce, nil
}
