package generator_test

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

// TestReportAmbiguities is an exploratory report, run with AMBIGUITY_SIZE=n.
func TestReportAmbiguities(t *testing.T) {
	n, err := strconv.Atoi(os.Getenv("AMBIGUITY_SIZE"))
	if err != nil {
		t.Skip("set AMBIGUITY_SIZE")
	}
	start := time.Now()
	amb := generator.FindAmbiguities(42, n)
	fmt.Printf("size %d: %d ambiguous strings in %v\n", n, len(amb), time.Since(start))
	for i, a := range amb {
		if i < 60 {
			fmt.Printf("%q %v\n", a.Input, a.Uses)
		}
	}
}
