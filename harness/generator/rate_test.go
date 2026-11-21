package generator_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// TestReportValidityRates is an exploratory report, run with GENERATOR_REPORT=1.
func TestReportValidityRates(t *testing.T) {
	if os.Getenv("GENERATOR_REPORT") == "" {
		t.Skip("set GENERATOR_REPORT=1")
	}
	asks := startOracles(t)
	rng := rand.New(rand.NewPCG(7, 7))
	for k := 1; k <= 43; k++ {
		total, ok, withEk, withEkOK := 0, 0, 0, 0
		var bad []string
		for i := 0; i < 300; i++ {
			shape := generator.AppendixC.Draw(rng)
			tree := generator.Generate(rng, k, shape.Size, shape.Depth)
			style := generator.Style(rng.IntN(2))
			s := tree.Print(style)
			v, err := asks.Judge(s)
			if err != nil {
				t.Fatal(err)
			}
			total++
			accepted := v.AcceptedByActiveOracle(k)
			if accepted {
				ok++
			} else if len(bad) < 6 {
				bad = append(bad, s)
			}
			if k <= 41 && slices.Contains(tree.Use(), requirement.Element(k)) {
				withEk++
				if accepted {
					withEkOK++
				}
			}
		}
		ekOK, ekBad := 0, []string(nil)
		if k <= 41 {
			for i := 0; i < 100; i++ {
				tree := generator.GenerateContaining(rng, k, generator.AppendixC, requirement.Element(k))
				s := tree.Print(generator.Style(rng.IntN(2)))
				v, err := asks.Judge(s)
				if err != nil {
					t.Fatal(err)
				}
				if v.AcceptedByActiveOracle(k) {
					ekOK++
				} else if len(ekBad) < 4 {
					ekBad = append(ekBad, s)
				}
			}
		}
		fmt.Printf("stage %2d valid %3d/%d  containing e_k valid %3d/100  rejected: %q\n", k, ok, total, ekOK, ekBad)
	}
}
