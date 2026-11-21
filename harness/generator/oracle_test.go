package generator_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

// startOracles starts the oracle servers for an integration test.
func startOracles(t *testing.T) oracle.Asks {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the oracle servers")
	}
	dir, err := filepath.Abs("../oracle")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir, oracle.Runtime{
		Env:     []string{"PATH=" + os.Getenv("PATH")},
		Stderr:  os.Stderr,
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := servers.Close(); err != nil {
			t.Error(err)
		}
	})
	return servers.Asks()
}

func TestExamples_shouldBeAcceptedByAnActiveOracle(t *testing.T) {
	// setup
	asks := startOracles(t)

	for _, ex := range examples {
		for _, style := range []generator.Style{generator.Compact, generator.Spaced} {
			input := ex.tree.Print(style)
			t.Run(fmt.Sprintf("stage %d %q", ex.stage, input), func(t *testing.T) {
				// execute
				v, err := asks.Judge(input)

				// assert
				if err != nil {
					t.Fatal(err)
				}
				if !v.AcceptedByActiveOracle(ex.stage) {
					t.Errorf("no oracle active at stage %d accepts %q (verdicts %v)", ex.stage, input, v)
				}
			})
		}
	}
}
