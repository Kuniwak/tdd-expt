package generator_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

func TestShrinkString(t *testing.T) {
	testCases := map[string]struct {
		s    string
		keep func(string) bool
		want string
	}{
		"keeps the needed substring": {
			s:    "Array.<(a|(b>",
			keep: func(s string) bool { return strings.Contains(s, "|(") },
			want: "|(",
		},
		"prefers the lexicographically first among the shortest": {
			s:    "ba",
			keep: func(s string) bool { return len(s) >= 1 },
			want: "a",
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := generator.ShrinkString(tc.s, tc.keep)

			// assert
			if got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestShrinkTree_shouldKeepTheElementAndShrinkTheRest(t *testing.T) {
	// setup: a large stage-20 tree that uses the union.
	rng := rand.New(rand.NewPCG(3, 3))
	tree := generator.GenerateContaining(rng, 20, generator.AppendixC, 3)
	keep := func(n *generator.Node) bool { return slices.Contains(n.Use(), requirement.Element(3)) }

	// execute
	got := generator.ShrinkTree(tree, generator.Compact, keep)

	// assert
	if s := got.Print(generator.Compact); s != "a|a" {
		t.Errorf("want %q, got %q (from %q)", "a|a", s, tree.Print(generator.Compact))
	}
}

func TestShrinkTree_shouldStayInTheLanguage(t *testing.T) {
	// setup: keep any tree with an arrow and a postfix "?", which tempts the
	// shrinker to put the "?" right after the arrow's return type.
	rng := rand.New(rand.NewPCG(5, 5))
	keep := func(n *generator.Node) bool {
		u := n.Use()
		return slices.Contains(u, requirement.Element(34)) && slices.Contains(u, requirement.Element(21))
	}
	for i := 0; i < 20; i++ {
		tree := generator.GenerateContaining(rng, 41, generator.AppendixC, 34)
		if !keep(tree) {
			continue
		}

		// execute
		got := generator.ShrinkTree(tree, generator.Compact, keep)

		// assert
		if !generator.InLanguage(got) {
			t.Errorf("shrunk to %q outside the language", got.Print(generator.Compact))
		}
	}
}
