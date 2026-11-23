package scorer_test

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
)

func TestScore_endToEnd(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the oracle and scoring servers")
	}
	// setup
	dir, err := filepath.Abs("../oracle")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer servers.Close()
	asks := servers.Asks()
	p := startSubject(t, "names", 60*time.Second)
	// The wrong input to shrink is chosen at random, so the smallest union
	// keeps the printing style of the chosen input (compact or spaced).
	testCases := map[string]struct {
		k    int
		want []protocol.Counterexample
	}{
		"stage 1 passes": {k: 1, want: nil},
		"stage 3 fails with the smallest union": {k: 3, want: []protocol.Counterexample{
			{Outcome: protocol.AcceptRejected, Input: "a|a"},
			{Outcome: protocol.AcceptRejected, Input: "a | a"},
		}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			cases, _, err := sample.Draw(rand.New(rand.NewPCG(1, uint64(tc.k))), tc.k, protocol.PerTurn, asks)
			if err != nil {
				t.Fatal(err)
			}

			// execute
			got, records, err := scorer.Score(cases, tc.k, protocol.PerTurn, 1, rand.New(rand.NewPCG(1, 1)), p.Call, asks.Judge)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if (got.Counterexample == nil) != (tc.want == nil) || got.Counterexample != nil && !slices.Contains(tc.want, *got.Counterexample) {
				t.Errorf("want %+v, got %+v (%d calls)", tc.want, got.Counterexample, len(records))
			}
		})
	}
}
