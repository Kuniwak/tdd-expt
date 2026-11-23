// Package sample draws the inputs scored at the end of a turn
// (formal-plan.md 1.5, "sample size").
package sample

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Case is one scored input and what the implementation must do with it.
type Case struct {
	Input string
	Mode  requirement.Mode
	Want  requirement.Requirement
	// Tree is the generated tree for valid inputs and the deleted-syntax
	// inputs of stage 43, printed in Style; it is nil for mutations.
	Tree  *generator.Node
	Style generator.Style
	// Verdicts are the oracles' verdicts on Input (recorded).
	Verdicts requirement.Verdicts
}

// Size is the number of valid and invalid inputs of a sample (formal-plan.md
// 1.5, DR-057).
type Size struct {
	Valid   int
	Invalid int
}

// Sizes of the two scopes.
var (
	PerTurnSize   = Size{Valid: 75, Invalid: 25}
	MilestoneSize = Size{Valid: 300, Invalid: 100}
)

// attemptsPerCase is the factor of N_max = 100 N.
const attemptsPerCase = 100

// Report records how a sample was drawn.
type Report struct {
	Attempts int
	// Filled is the number of invalid slots filled with valid inputs because
	// the attempt cap was reached first.
	Filled int
}

// sampler holds the state of drawing one sample.
type sampler struct {
	plan  stage.Plan
	rng   *rand.Rand
	k     int
	scope protocol.Scope
	judge func(string) (requirement.Verdicts, error)
	seen  map[string]bool
}

// Draw draws the sample of stage k for the scope. Inputs are distinct (input
// and mode). Drawing stops after N_max = 100 N attempts, an attempt being a
// candidate judged by the oracles. If the invalid inputs fall short then, the
// missing ones are replaced by valid inputs drawn with up to N_max more
// attempts, and the report records how many (formal-plan.md 1.5).
func Draw(rng *rand.Rand, k int, scope protocol.Scope, asks oracle.Asks) ([]Case, Report, error) {
	return DrawIn(stage.Full, rng, k, scope, asks)
}

// DrawIn draws the sample of stage k of the plan for the scope, as Draw does.
func DrawIn(p stage.Plan, rng *rand.Rand, k int, scope protocol.Scope, asks oracle.Asks) ([]Case, Report, error) {
	size := PerTurnSize
	if scope == protocol.Milestone {
		size = MilestoneSize
	}
	return DrawSizedIn(p, rng, k, scope, size, asks)
}

// DrawSized draws a sample of the scope as Draw does, with the given size.
func DrawSized(rng *rand.Rand, k int, scope protocol.Scope, size Size, asks oracle.Asks) ([]Case, Report, error) {
	return DrawSizedIn(stage.Full, rng, k, scope, size, asks)
}

// DrawSizedIn draws a sample of stage k of the plan as DrawIn does, with the
// given size.
func DrawSizedIn(p stage.Plan, rng *rand.Rand, k int, scope protocol.Scope, size Size, asks oracle.Asks) ([]Case, Report, error) {
	s := sampler{plan: p, rng: rng, k: k, scope: scope, judge: asks.Judge, seen: map[string]bool{}}
	limit := attemptsPerCase * (size.Valid + size.Invalid)
	var valid, invalid []Case
	var rep Report
	draw := func(category func() (Case, bool, error), into *[]Case) error {
		c, ok, err := category()
		rep.Attempts++
		if ok {
			*into = append(*into, c)
		}
		return err
	}
	for rep.Attempts < limit && (len(valid) < size.Valid || len(invalid) < size.Invalid) {
		var err error
		if len(invalid) < size.Invalid && (len(valid) >= size.Valid || s.rng.IntN(size.Valid+size.Invalid) < size.Invalid) {
			err = draw(s.invalid, &invalid)
		} else {
			err = draw(s.valid, &valid)
		}
		if err != nil {
			return nil, rep, err
		}
	}
	for want := size.Valid + size.Invalid - len(invalid); len(valid) < want && rep.Attempts < 2*limit; {
		before := len(valid)
		if err := draw(s.valid, &valid); err != nil {
			return nil, rep, err
		}
		if len(valid) > before && len(valid) > size.Valid {
			rep.Filled++
		}
	}
	if len(valid)+len(invalid) < size.Valid+size.Invalid {
		return nil, rep, fmt.Errorf("sample: stage %d drew only %d valid and %d invalid inputs in %d attempts", k, len(valid), len(invalid), rep.Attempts)
	}
	return slices.Concat(valid, invalid), rep, nil
}

func (s *sampler) mode() requirement.Mode {
	if s.k < stage.Mode {
		return requirement.ModeNone
	}
	// Milestone scopes of stages 42 and 43 include the plan's modes and
	// modeless calls equally (formal-plan.md 1.5, 3.4).
	calls := append([]requirement.Mode{requirement.ModeNone}, requirement.Modes(s.plan)...)
	return calls[s.rng.IntN(len(calls))]
}

// generationStage is the stage whose elements generated trees use: the
// plan's syntax stage of k. Stage 43 generates from the elements before the
// deletion so that the deleted "/" union appears (the set D,
// formal-plan.md 1.4).
func (s *sampler) generationStage() int {
	return s.plan.Syntax(s.k)
}

func (s *sampler) tree() *generator.Node {
	if s.scope == protocol.PerTurn && s.k <= stage.LastSyntax {
		return generator.GenerateContaining(s.rng, s.k, generator.AppendixC, requirement.Element(s.k))
	}
	shape := generator.AppendixC.Draw(s.rng)
	return generator.Generate(s.rng, s.generationStage(), shape.Size, shape.Depth)
}

func (s *sampler) fresh(c Case) bool {
	key := fmt.Sprintf("%d\x00%s", c.Mode, c.Input)
	if s.seen[key] {
		return false
	}
	s.seen[key] = true
	return true
}

// valid draws a generated input. A modeless call is kept if the requirement
// is accept, and at stage 43 also if the input uses the deleted "/" union
// (reject); a call in a mode is kept with the mode's requirement.
func (s *sampler) valid() (Case, bool, error) {
	t := s.tree()
	style := generator.Style(s.rng.IntN(2))
	c := Case{Input: t.Print(style), Mode: s.mode(), Tree: t, Style: style}
	v, err := s.judge(c.Input)
	if err != nil {
		return Case{}, false, err
	}
	c.Verdicts = v
	c.Want = requirement.Decide(requirement.Input{Plan: s.plan, Stage: s.k, Mode: c.Mode, Generated: true, Use: t.Use(), Verdicts: v})
	keep := c.Want == requirement.Accept ||
		c.Mode != requirement.ModeNone && c.Want == requirement.Reject && requirement.AllIntroducedIn(s.plan, t.Use(), s.k) ||
		requirement.Deleted(t.Use(), s.k)
	return c, keep && s.fresh(c), nil
}

// invalid draws a mutation of a valid input, kept if all four oracles reject
// it (formal-plan.md 1.5 requirement 3).
func (s *sampler) invalid() (Case, bool, error) {
	base, ok, err := s.validBase()
	if err != nil || !ok {
		return Case{}, false, err
	}
	in := generator.Mutate(s.rng, base)
	c := Case{Input: in, Mode: s.mode(), Want: requirement.Reject}
	v, err := s.judge(in)
	if err != nil {
		return Case{}, false, err
	}
	c.Verdicts = v
	return c, v.RejectedByAll() && s.fresh(c), nil
}

// validBase draws a generated input accepted by an active oracle, the base of
// a mutation.
func (s *sampler) validBase() (string, bool, error) {
	t := s.tree()
	in := t.Print(generator.Style(s.rng.IntN(2)))
	v, err := s.judge(in)
	if err != nil {
		return "", false, err
	}
	ok := requirement.AllIntroducedIn(s.plan, t.Use(), s.k) && v.AcceptedByActiveOracleIn(s.plan, s.k) && len([]rune(in)) >= 1
	return in, ok, nil
}
