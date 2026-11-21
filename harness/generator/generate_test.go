package generator_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"pgregory.net/rapid"
)

// drawTree draws a stage, a size, a depth, and a tree generated from them.
func drawTree(t *rapid.T) (k, size, depth int, tree *generator.Node) {
	k = rapid.IntRange(1, stage.Count).Draw(t, "stage")
	size = rapid.IntRange(1, 30).Draw(t, "size")
	depth = rapid.IntRange(1, 23).Draw(t, "depth")
	seed := rapid.Uint64().Draw(t, "seed")
	return k, size, depth, generator.Generate(rand.New(rand.NewPCG(seed, 0)), k, size, depth)
}

func TestGenerate_shouldUseOnlyIntroducedElements(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// execute
		k, _, _, tree := drawTree(t)

		// assert
		if !requirement.AllIntroduced(tree.Use(), k) {
			t.Fatalf("stage %d: %q uses %v", k, tree.Print(generator.Compact), tree.Use())
		}
	})
}

func TestGenerate_shouldStayWithinTheDepth(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// execute
		_, _, depth, tree := drawTree(t)

		// assert
		if tree.Depth() > depth {
			t.Fatalf("depth %d > %d: %q", tree.Depth(), depth, tree.Print(generator.Compact))
		}
	})
}

func TestGenerate_shouldAvoidTheExcludedForms(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// execute
		k, _, _, tree := drawTree(t)
		s := tree.Print(generator.Compact)

		// assert
		if strings.Contains(s, "*/") {
			t.Fatalf("contains */: %q", s)
		}
		for _, bad := range []string{"......", "??", "!!", "==", "?=?"} {
			if strings.Contains(s, bad) && !strings.Contains(s, `"`) {
				t.Fatalf("stacked modifier %q in %q", bad, s)
			}
		}
		if k < generator.FunctionNameStage && containsIdent(s, "function") && !strings.Contains(s, "function(") {
			t.Fatalf("stage %d: bare function in %q", k, s)
		}
	})
}

func containsIdent(s, ident string) bool {
	for i := strings.Index(s, ident); i >= 0; {
		end := i + len(ident)
		before := i == 0 || !isIdentChar(s[i-1])
		after := end == len(s) || !isIdentChar(s[end])
		if before && after {
			return true
		}
		j := strings.Index(s[i+1:], ident)
		if j < 0 {
			return false
		}
		i += 1 + j
	}
	return false
}

func isIdentChar(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func TestGenerate_shouldStayInTheLanguage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// execute
		_, _, _, tree := drawTree(t)

		// assert
		if !generator.InLanguage(tree) {
			t.Fatalf("not in the language: %q", tree.Print(generator.Compact))
		}
	})
}
