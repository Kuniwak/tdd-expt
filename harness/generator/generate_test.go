package generator_test

import (
	"math"
	"math/rand/v2"
	"os"
	"strconv"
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
		if k < generator.FunctionNameStage && containsIdent(s, "function") && !strings.Contains(s, "function(") {
			t.Fatalf("stage %d: bare function in %q", k, s)
		}
		if nullableOnUnknown(tree) {
			t.Fatalf("nullable modifier on the unknown type through modifiers in %q", s)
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

func TestGenerate_shouldNeverUseFunctionAsAnIdentifier(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// execute
		_, _, _, tree := drawTree(t)

		// assert
		var walk func(n *generator.Node)
		walk = func(n *generator.Node) {
			if n.Kind == generator.Name && n.Text == "function" {
				t.Fatalf("identifier function in %q", tree.Print(generator.Compact))
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(tree)
	})
}

func TestGenerate_shouldProduceNestedArrays(t *testing.T) {
	// setup: nested arrays are realistic and unambiguous (DR-089).
	rng := rand.New(rand.NewPCG(8, 8))
	found := false

	// execute
	for i := 0; i < 20000 && !found; i++ {
		found = strings.Contains(generator.Generate(rng, 6, 3, 3).Print(generator.Compact), "[][]")
	}

	// assert
	if !found {
		t.Error("want a nested array such as a[][] at stage 6")
	}
}

// nullableOnUnknown reports whether a nullable "?" (prefix or postfix)
// reaches the lone unknown type through a chain of modifiers and array
// postfixes (formal-plan.md 1.5, DR-089). Stacked modifiers on other operands
// ("??a", "a[][]") are generated.
func nullableOnUnknown(n *generator.Node) bool {
	if n.Kind == generator.PrefixNullable || n.Kind == generator.PostfixNullable {
		c := n.Children[0]
		for {
			switch c.Kind {
			case generator.PrefixNullable, generator.PrefixNonNull, generator.PrefixVariadic, generator.PostfixOptional,
				generator.PostfixNullable, generator.PostfixNonNull, generator.PostfixVariadic, generator.ArrayPostfix:
				c = c.Children[0]
				continue
			}
			break
		}
		if c.Kind == generator.Unknown {
			return true
		}
	}
	for _, c := range n.Children {
		if nullableOnUnknown(c) {
			return true
		}
	}
	return false
}

// assumptions-goal2.md G46: a name is a reserved word with the probability
// measured from the fixtures (distribution/reserved.tsv); a reserved word not
// listed there (such as "import", which never appears as a name) is not drawn.
func TestGenerate_shouldDrawReservedWordsAsNamesAtTheMeasuredRates(t *testing.T) {
	// setup
	tsv, err := os.ReadFile("distribution/reserved.tsv")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{}
	for _, line := range strings.Split(strings.TrimSpace(string(tsv)), "\n")[1:] {
		f := strings.Split(line, "\t")
		p, err := strconv.ParseFloat(f[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		want[f[0]] = p
	}
	if want["this"] == 0 {
		t.Fatal("want this in reserved.tsv")
	}
	rng := rand.New(rand.NewPCG(46, 46))
	const n = 2_000_000
	counts := map[string]int{}

	// execute: a tree of size 1 at stage 1 is a single name.
	for i := 0; i < n; i++ {
		counts[generator.Generate(rng, 1, 1, 1).Text]++
	}

	// assert
	for w, p := range want {
		sd := math.Sqrt(p * (1 - p) / n)
		if got := float64(counts[w]) / n; math.Abs(got-p) > 5*sd+1.0/n {
			t.Errorf("%s: want about %v, got %v", w, p, got)
		}
	}
	for _, w := range []string{"typeof", "import", "new", "this", "module", "external", "event", "function"} {
		if _, listed := want[w]; !listed && counts[w] > 0 {
			t.Errorf("%s drawn %d times", w, counts[w])
		}
	}
}
