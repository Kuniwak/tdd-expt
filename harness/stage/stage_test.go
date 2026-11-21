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

func TestRequest_shouldPrefixFixedSentenceAtFirstStage(t *testing.T) {
	// setup
	want := "TypeScript で、JSDoc の型式を構文解析して構文木を返すパーサを、既存の JSDoc パーサを使わずに一から作りたいです。入口は `src/index.ts` から export する `parse(input: string)` にして、構文エラーのときは例外を投げてください。まずは型名（識別子）を読めるようにして。"

	// execute
	got := stage.Request(stage.TypeA, 1)

	// assert
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}
