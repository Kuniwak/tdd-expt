package stage_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestDialectOf(t *testing.T) {
	testCases := map[string]struct {
		stage int
		want  stage.Dialect
	}{
		"first JSDoc stage":   {stage: 1, want: stage.JSDoc},
		"last JSDoc stage":    {stage: 19, want: stage.JSDoc},
		"first Closure stage": {stage: 20, want: stage.Closure},
		"last Closure stage":  {stage: 28, want: stage.Closure},
		"first JSDuck stage":  {stage: 29, want: stage.JSDuck},
		"last JSDuck stage":   {stage: 32, want: stage.JSDuck},
		"first TS stage":      {stage: 33, want: stage.TypeScript},
		"last syntax stage":   {stage: 41, want: stage.TypeScript},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := stage.DialectOf(tc.stage)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
