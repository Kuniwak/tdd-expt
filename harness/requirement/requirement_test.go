package requirement_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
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
				Verdicts:  requirement.Verdicts{JSDoc: true},
			},
			want: requirement.Accept,
		},
		"input accepted only by an oracle not yet active has no requirement": {
			input: requirement.Input{
				Stage:     1,
				Generated: true,
				Use:       []requirement.Element{1},
				Verdicts:  requirement.Verdicts{Closure: true},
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
				Verdicts:  requirement.Verdicts{JSDoc: true},
			},
			want: requirement.None,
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
