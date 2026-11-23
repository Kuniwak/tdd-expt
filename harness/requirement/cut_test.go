package requirement_test

import (
	"reflect"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

var (
	cutTS     = stage.PlanOf(stage.CutTypeScript)
	cutJSDuck = stage.PlanOf(stage.CutTypeScriptAndJSDuck)
)

func TestModes_shouldBeThoseOfTheDialectsLeft(t *testing.T) {
	testCases := map[string]struct {
		plan stage.Plan
		want []requirement.Mode
	}{
		"no cut":             {stage.Full, []requirement.Mode{requirement.ModeJSDoc, requirement.ModeClosure, requirement.ModeTS}},
		"TypeScript cut":     {cutTS, []requirement.Mode{requirement.ModeJSDoc, requirement.ModeClosure}},
		"and JSDuck cut too": {cutJSDuck, []requirement.Mode{requirement.ModeJSDoc, requirement.ModeClosure}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := requirement.Modes(tc.plan)

			// assert
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestDecide_afterACut(t *testing.T) {
	onlyTS := requirement.Verdicts{stage.TypeScript: true}
	testCases := map[string]struct {
		input requirement.Input
		want  requirement.Requirement
	}{
		"an input accepted only by TypeScript is accepted at the mode stage of the full plan": {
			input: requirement.Input{Plan: stage.Full, Stage: stage.Mode, Generated: true, Use: []requirement.Element{1}, Verdicts: onlyTS},
			want:  requirement.Accept,
		},
		"an input accepted only by TypeScript has no requirement at the mode stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Mode, Generated: true, Use: []requirement.Element{1}, Verdicts: onlyTS},
			want:  requirement.None,
		},
		"an input with a TypeScript element has no requirement at the mode stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Mode, Generated: true, Use: []requirement.Element{1, 34}, Verdicts: requirement.Verdicts{stage.JSDoc: true, stage.TypeScript: true}},
			want:  requirement.None,
		},
		"a call in a mode with a TypeScript element has no requirement after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Mode, Mode: requirement.ModeJSDoc, Generated: true, Use: []requirement.Element{34}, Verdicts: requirement.Verdicts{stage.JSDoc: true}},
			want:  requirement.None,
		},
		"a call in a mode follows its oracle on the elements left after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Mode, Mode: requirement.ModeClosure, Generated: true, Use: []requirement.Element{32}, Verdicts: requirement.Verdicts{stage.JSDuck: true}},
			want:  requirement.Reject,
		},
		"an input of JSDuck's elements is accepted at the mode stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Mode, Generated: true, Use: []requirement.Element{29, 32}, Verdicts: requirement.Verdicts{stage.JSDuck: true}},
			want:  requirement.Accept,
		},
		"an input of JSDuck's elements has no requirement after JSDuck is cut": {
			input: requirement.Input{Plan: cutJSDuck, Stage: stage.Mode, Generated: true, Use: []requirement.Element{29}, Verdicts: requirement.Verdicts{stage.JSDuck: true, stage.Closure: true}},
			want:  requirement.None,
		},
		"an input accepted only by JSDuck has no requirement after JSDuck is cut": {
			input: requirement.Input{Plan: cutJSDuck, Stage: stage.Mode, Generated: true, Use: []requirement.Element{1}, Verdicts: requirement.Verdicts{stage.JSDuck: true}},
			want:  requirement.None,
		},
		"an input of Closure's elements is accepted at the mode stage after JSDuck is cut": {
			input: requirement.Input{Plan: cutJSDuck, Stage: stage.Mode, Generated: true, Use: []requirement.Element{27, 28}, Verdicts: requirement.Verdicts{stage.Closure: true}},
			want:  requirement.Accept,
		},
		"the deleted union is rejected at the deletion stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Deletion, Generated: true, Use: []requirement.Element{1, 31}, Verdicts: requirement.Verdicts{stage.JSDuck: true}},
			want:  requirement.Reject,
		},
		"JSDuck's other elements are accepted at the deletion stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Deletion, Generated: true, Use: []requirement.Element{32}, Verdicts: requirement.Verdicts{stage.JSDuck: true}},
			want:  requirement.Accept,
		},
		"a TypeScript element has no requirement at the deletion stage after TypeScript is cut": {
			input: requirement.Input{Plan: cutTS, Stage: stage.Deletion, Mode: requirement.ModeJSDoc, Generated: true, Use: []requirement.Element{33}, Verdicts: requirement.Verdicts{stage.JSDoc: true}},
			want:  requirement.None,
		},
		"a syntax stage left by a cut decides as in the full plan": {
			input: requirement.Input{Plan: cutJSDuck, Stage: 28, Generated: true, Use: []requirement.Element{28}, Verdicts: requirement.Verdicts{stage.Closure: true}},
			want:  requirement.Accept,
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

func TestDecide_shouldPanicOutsideThePlan(t *testing.T) {
	testCases := map[string]requirement.Input{
		"a cut stage":                         {Plan: cutTS, Stage: 33},
		"the deletion stage after JSDuck cut": {Plan: cutJSDuck, Stage: stage.Deletion},
		"the TypeScript mode after its cut":   {Plan: cutTS, Stage: stage.Mode, Mode: requirement.ModeTS},
	}

	for name, in := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			defer func() {
				if recover() == nil {
					t.Error("want a panic")
				}
			}()

			// execute
			requirement.Decide(in)
		})
	}
}

func TestAllIntroducedIn_shouldKeepTheElementsOfTheLastSyntaxStageLeft(t *testing.T) {
	testCases := map[string]struct {
		plan stage.Plan
		k    int
		use  []requirement.Element
		want bool
	}{
		"JSDuck's last element at the mode stage after TypeScript cut": {cutTS, stage.Mode, []requirement.Element{32}, true},
		"TypeScript's first element at the mode stage after its cut":   {cutTS, stage.Mode, []requirement.Element{33}, false},
		"the deleted union at the deletion stage after TypeScript cut": {cutTS, stage.Deletion, []requirement.Element{31}, false},
		"Closure's last element at the mode stage after JSDuck cut":    {cutJSDuck, stage.Mode, []requirement.Element{28}, true},
		"JSDuck's first element at the mode stage after its cut":       {cutJSDuck, stage.Mode, []requirement.Element{29}, false},
		"TypeScript's last element at the mode stage of the full plan": {stage.Full, stage.Mode, []requirement.Element{41}, true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := requirement.AllIntroducedIn(tc.plan, tc.use, tc.k)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
