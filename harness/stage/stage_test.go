package stage_test

import (
	"strings"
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

func TestIsMilestone_shouldMatchFormalPlan(t *testing.T) {
	// setup
	want := map[int]bool{19: true, 28: true, 32: true, 41: true, 42: true, 43: true}

	for k := 1; k <= stage.Count; k++ {
		// execute
		got := stage.IsMilestone(k)

		// assert
		if got != want[k] {
			t.Errorf("stage %d: want %v, got %v", k, want[k], got)
		}
	}
}

func TestRequest_shouldPanicOutsideTheStages(t *testing.T) {
	testCases := map[string]int{"before the first": 0, "after the last": stage.Count + 1}

	for name, k := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			defer func() {
				r := recover()
				if s, ok := r.(string); !ok || !strings.HasPrefix(s, "stage:") {
					t.Errorf("want a stage panic, got %v", r)
				}
			}()

			// execute
			stage.Request(stage.TypeA, k)
		})
	}
}

func TestContinuation_shouldIntroduceTheExistingProjectBeforeTheRequest(t *testing.T) {
	// execute
	got := stage.Continuation(stage.TypeB, 11)

	// assert: the facts of the fixed sentence of stage 1, then the request
	// of the stage, and no fixed sentence of a new project.
	if !strings.HasSuffix(got, stage.Request(stage.TypeB, 11)) {
		t.Errorf("want the request of stage 11 at the end, got %q", got)
	}
	for _, fact := range []string{"TypeScript", "JSDoc の型式", "既存の JSDoc パーサ", "`src/index.ts`", "`parse(input: string)`", "例外"} {
		if !strings.Contains(got, fact) {
			t.Errorf("want %q in the note on the project, got %q", fact, got)
		}
	}
	if strings.Contains(got, "作りたいです") {
		t.Errorf("an existing project must not be asked for from scratch: %q", got)
	}
}

func TestContinuation_shouldRefuseStageOne(t *testing.T) {
	// assert: stage 1 starts a new project, never an existing one.
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	stage.Continuation(stage.TypeA, 1)
}
