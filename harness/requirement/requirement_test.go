package requirement_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestDecide(t *testing.T) {
	testCases := map[string]struct {
		input requirement.Input
		want  requirement.Requirement
	}{
		"generated input accepted by an active oracle must be accepted": {
			input: requirement.Input{
				Stage:     1,
				Generated: true,
				Use:       []requirement.Element{1},
				Verdicts:  requirement.Verdicts{stage.JSDoc: true},
			},
			want: requirement.Accept,
		},
		"input accepted only by an oracle not yet active has no requirement": {
			input: requirement.Input{
				Stage:     1,
				Generated: true,
				Use:       []requirement.Element{1},
				Verdicts:  requirement.Verdicts{stage.Closure: true},
			},
			want: requirement.None,
		},
		"input rejected by all four oracles must be rejected": {
			input: requirement.Input{
				Stage:     1,
				Generated: false,
				Verdicts:  requirement.Verdicts{},
			},
			want: requirement.Reject,
		},
		"input using an element not yet introduced has no requirement": {
			input: requirement.Input{
				Stage:     3,
				Generated: true,
				Use:       []requirement.Element{1, 5},
				Verdicts:  requirement.Verdicts{stage.JSDoc: true},
			},
			want: requirement.None,
		},
		"input using the deleted slash union must be rejected at the deletion stage": {
			input: requirement.Input{
				Stage:     43,
				Generated: true,
				Use:       []requirement.Element{1, 31},
				Verdicts:  requirement.Verdicts{stage.JSDuck: true},
			},
			want: requirement.Reject,
		},
		"input without the slash union must still be accepted at the deletion stage": {
			input: requirement.Input{
				Stage:     43,
				Generated: true,
				Use:       []requirement.Element{1, 3},
				Verdicts:  requirement.Verdicts{stage.JSDoc: true},
			},
			want: requirement.Accept,
		},
		"input using the slash union must be accepted before the deletion stage": {
			input: requirement.Input{
				Stage:     42,
				Generated: true,
				Use:       []requirement.Element{1, 31},
				Verdicts:  requirement.Verdicts{stage.JSDuck: true},
			},
			want: requirement.Accept,
		},
		"generated input rejected by the mode's oracle must be rejected in that mode": {
			input: requirement.Input{
				Stage:     42,
				Mode:      requirement.ModeClosure,
				Generated: true,
				Use:       []requirement.Element{1, 13},
				Verdicts:  requirement.Verdicts{stage.JSDoc: true},
			},
			want: requirement.Reject,
		},
		"generated input accepted by the mode's oracle must be accepted in that mode": {
			input: requirement.Input{
				Stage:     42,
				Mode:      requirement.ModeClosure,
				Generated: true,
				Use:       []requirement.Element{1, 3},
				Verdicts:  requirement.Verdicts{stage.JSDoc: true, stage.Closure: true},
			},
			want: requirement.Accept,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := requirement.Decide(tc.input)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestMode_Argument(t *testing.T) {
	testCases := map[string]struct {
		mode requirement.Mode
		want string
	}{
		"jsdoc":      {mode: requirement.ModeJSDoc, want: "jsdoc"},
		"closure":    {mode: requirement.ModeClosure, want: "closure"},
		"typescript": {mode: requirement.ModeTS, want: "typescript"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.mode.Argument()

			// assert
			if got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestElement_Introduced(t *testing.T) {
	testCases := map[string]struct {
		e    requirement.Element
		k    int
		want bool
	}{
		"element of the current stage":        {e: 5, k: 5, want: true},
		"element of a later stage":            {e: 6, k: 5, want: false},
		"slash union before the deletion":     {e: requirement.SlashUnion, k: stage.Mode, want: true},
		"slash union at the deletion stage":   {e: requirement.SlashUnion, k: stage.Deletion, want: false},
		"other element at the deletion stage": {e: 30, k: stage.Deletion, want: true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.e.Introduced(tc.k)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestDecide_shouldPanicOutsideTheDomain(t *testing.T) {
	testCases := map[string]requirement.Input{
		"stage before the first":     {Stage: 0},
		"stage after the last":       {Stage: stage.Count + 1},
		"mode before the mode stage": {Stage: stage.Mode - 1, Mode: requirement.ModeClosure},
	}

	for name, in := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			defer func() {
				if recover() == nil {
					t.Error("want panic, got none")
				}
			}()

			// execute
			requirement.Decide(in)
		})
	}
}
