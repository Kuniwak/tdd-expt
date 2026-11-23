package generator_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

func TestRecognize_shouldRecoverLargeTreesQuickly(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	rng := rand.New(rand.NewPCG(3, 5))
	var worst time.Duration
	for i := 0; i < 2000; i++ {
		k := 1 + rng.IntN(43)
		tree := generator.Generate(rng, k, 9+rng.IntN(52), 3+rng.IntN(8))
		x := tree.Print(generator.Spaced)
		start := time.Now()
		use, ok := generator.Recognize(x)
		worst = max(worst, time.Since(start))
		if !ok || !slices.Equal(use, tree.Use()) {
			t.Fatalf("%q: want %v, got %v %v", x, tree.Use(), use, ok)
		}
	}
	t.Logf("worst %v", worst)
	if worst > 2*time.Second {
		t.Errorf("want each recognition under 2s, worst %v", worst)
	}
}

func TestRecognize_shouldRecognizeUnionsOfThousandsOfOperandsQuickly(t *testing.T) {
	// Appendix C draws sizes up to 2683, and a union at that size has
	// thousands of operands; the test takes 1000 of a few kinds, including
	// module paths whose "/" are not separators and arrows whose return type
	// could take the rest of the union.
	ops := func(arrow, ret string) []string {
		return []string{"event:Od0tJ6z", "A", "*", "function()!", `"Lp7YL"`, "module:K/j0jw/GGc[]",
			"16", "...function()", "(event:e)", "!module:Eio6/c1MO?", "()" + arrow + "a", "function()" + ret + "b"}
	}
	testCases := map[string]struct {
		sep string
		ops []string
	}{
		"compact":       {sep: "|", ops: ops("=>", ":")},
		"spaced":        {sep: " | ", ops: ops(" => ", ": ")},
		"slash compact": {sep: "/", ops: ops("=>", ":")},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			var parts []string
			for i := 0; i < 1000; i++ {
				op := tc.ops[i%len(tc.ops)]
				if tc.sep == "/" && i < 999 && (op == "*" || strings.Contains(op, ")") && !strings.HasSuffix(op, ")")) {
					// "*/" is outside the language (DR-087), and an
					// arrow or a function with a return type before "/"
					// would take the rest as its return type.
					op = "(" + op + ")"
				}
				parts = append(parts, op)
			}
			x := strings.Join(parts, tc.sep)
			start := time.Now()

			// execute
			_, ok := generator.Recognize(x)

			// assert
			if elapsed := time.Since(start); !ok || elapsed > 2*time.Second {
				t.Errorf("want recognized within 2s, got %v in %v", ok, elapsed)
			}
		})
	}
}
