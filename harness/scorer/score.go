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
// the first call that times out or cannot be made, which becomes the only
// counterexample. Otherwise, if some calls were wrong, it chooses up to limit
// wrong inputs (protocol.CounterexampleLimit) uniformly at random without
// replacement with pick (derived by sample.Key.PickRand) and shrinks each to
// a locally minimal counterexample that keeps the requirement and, in the
// per-turn scope, the stage's element. Counterexamples shrunk to the same
// input and mode are sent once, so fewer than limit may be returned. It
// returns the protocol result and the records of the sample's calls (not the
// shrinking calls).
func Score(cases []sample.Case, k int, scope protocol.Scope, limit int, pick *rand.Rand, call Call, judge Judge) (protocol.Result, []Record, error) {
	return ScoreIn(stage.Full, cases, k, scope, limit, pick, call, judge)
}

// ScoreIn scores the cases of stage k of the plan as Score does; shrinking
// keeps the requirement of the plan's stage.
func ScoreIn(p stage.Plan, cases []sample.Case, k int, scope protocol.Scope, limit int, pick *rand.Rand, call Call, judge Judge) (protocol.Result, []Record, error) {
	if limit < 1 {
		panic("scorer: Score needs a limit of at least 1")
	}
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
	var ces []protocol.Counterexample
	for _, c := range choose(wrong, limit, pick) {
		ce, err := shrink(p, c, k, scope, call, judge)
		if err != nil {
			return protocol.Result{}, records, err
		}
		// Inputs that shrink to the same counterexample are sent once.
		if !slices.Contains(ces, *ce) {
			ces = append(ces, *ce)
		}
	}
	return protocol.Several(ces), records, nil
}

// choose draws up to limit of the wrong cases uniformly at random without
// replacement, in the order drawn: each draw takes pick.IntN of the cases
// left, so the first draw is the one a limit of 1 makes (assumption G55).
func choose(wrong []sample.Case, limit int, pick *rand.Rand) []sample.Case {
	left := slices.Clone(wrong)
	var out []sample.Case
	for len(out) < limit && len(left) > 0 {
		i := pick.IntN(len(left))
		out = append(out, left[i])
		left = slices.Delete(left, i, i+1)
	}
	return out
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
func shrink(p stage.Plan, c sample.Case, k int, scope protocol.Scope, call Call, judge Judge) (*protocol.Counterexample, error) {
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
			if requirement.Decide(requirement.Input{Plan: p, Stage: k, Mode: c.Mode, Generated: true, Use: use, Verdicts: v}) != c.Want {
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
