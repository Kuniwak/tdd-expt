package generator_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

func TestNode_PrintAndUse_shouldMatchTheStageExamples(t *testing.T) {
	for _, ex := range examples {
		t.Run(fmt.Sprintf("stage %d", ex.stage), func(t *testing.T) {
			// execute
			got := ex.tree.Print(generator.Compact)
			use := ex.tree.Use()

			// assert
			if got != ex.want {
				t.Errorf("print: want %q, got %q", ex.want, got)
			}
			if !slices.Equal(use, ex.use) {
				t.Errorf("use: want %v, got %v", ex.use, use)
			}
		})
	}
}

func TestNode_Print_shouldSpaceSeparatorsInTheSpacedStyle(t *testing.T) {
	// setup
	tree := n(generator.Arrow, "", n(generator.Param, "a", n(generator.Union, "", name("b"), name("c"))), n(generator.Record, "", n(generator.Field, "d", name("e")), n(generator.Field, "f")))

	// execute
	got := tree.Print(generator.Spaced)

	// assert
	if want := "(a: b | c) => {d: e, f}"; got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestNode_SizeAndDepth_shouldCountLikeAppendixC(t *testing.T) {
	testCases := map[string]struct {
		tree        *generator.Node
		size, depth int
	}{
		"name":         {tree: name("a"), size: 1, depth: 1},
		"namepath":     {tree: n(generator.StaticMember, "", n(generator.StaticMember, "", name("a"), name("b")), name("c")), size: 3, depth: 1},
		"union":        {tree: n(generator.Union, "", name("a"), name("b"), name("c")), size: 4, depth: 2},
		"nested apply": {tree: n(generator.Apply, "", name("A"), n(generator.Apply, "", name("A"), name("b"))), size: 5, depth: 3},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			size, depth := tc.tree.Size(), tc.tree.Depth()

			// assert
			if size != tc.size || depth != tc.depth {
				t.Errorf("want (%d, %d), got (%d, %d)", tc.size, tc.depth, size, depth)
			}
		})
	}
}
