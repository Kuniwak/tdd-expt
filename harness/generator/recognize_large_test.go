package generator_test

import (
	"math/rand/v2"
	"slices"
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
