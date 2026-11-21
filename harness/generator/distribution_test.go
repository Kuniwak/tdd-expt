package generator_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

func TestDistribution_Draw_shouldFollowTheWeights(t *testing.T) {
	// setup
	d := generator.MustParseDistribution("depth\tsize\tweight\n1\t1\t0.25\n2\t3\t0.75\n")
	rng := rand.New(rand.NewPCG(1, 2))
	counts := map[generator.Shape]int{}

	// execute
	for i := 0; i < 10000; i++ {
		counts[d.Draw(rng)]++
	}

	// assert
	if got := float64(counts[generator.Shape{Depth: 2, Size: 3}]) / 10000; math.Abs(got-0.75) > 0.02 {
		t.Errorf("want about 0.75, got %v", got)
	}
}

func TestAppendixC_MaxDepth(t *testing.T) {
	// execute
	got := generator.AppendixC.MaxDepth()

	// assert
	if got != 23 {
		t.Errorf("want 23, got %d", got)
	}
}
