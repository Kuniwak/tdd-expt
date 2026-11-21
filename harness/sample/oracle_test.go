package sample_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func startOracles(t *testing.T) oracle.Asks {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the oracle servers")
	}
	dir, err := filepath.Abs("../oracle")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = servers.Close() })
	return servers.Asks()
}

func TestDraw_withTheRealOracles(t *testing.T) {
	// setup
	asks := startOracles(t)
	testCases := []struct {
		k     int
		scope protocol.Scope
	}{
		{1, protocol.PerTurn}, {8, protocol.PerTurn}, {19, protocol.Milestone}, {31, protocol.PerTurn},
		{33, protocol.PerTurn}, {38, protocol.PerTurn}, {41, protocol.Milestone},
		{stage.Mode, protocol.Milestone}, {stage.Deletion, protocol.Milestone},
	}

	for _, tc := range testCases {
		t.Run(stageName(tc.k), func(t *testing.T) {
			// execute
			start := time.Now()
			cases, rep, err := sample.Draw(rand.New(rand.NewPCG(uint64(tc.k), 9)), tc.k, tc.scope, asks)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			modes, deleted := 0, 0
			for _, c := range cases {
				if c.Mode != requirement.ModeNone {
					modes++
				}
				if c.Tree != nil && requirement.Deleted(c.Tree.Use(), tc.k) {
					deleted++
				}
				if tc.scope == protocol.PerTurn && c.Tree != nil && !contains(c.Tree.Use(), requirement.Element(tc.k)) {
					t.Errorf("per-turn input %q lacks e_%d", c.Input, tc.k)
				}
			}
			t.Logf("stage %d: %d cases, %d attempts, %d filled, %d modes, %d deleted, %v; e.g. %q",
				tc.k, len(cases), rep.Attempts, rep.Filled, modes, deleted, time.Since(start), cases[len(cases)-1].Input)
			if rep.Filled > 0 {
				t.Errorf("filled %d invalid slots", rep.Filled)
			}
			if tc.k == stage.Mode && modes == 0 || tc.k == stage.Deletion && deleted == 0 {
				t.Errorf("stage %d sample lacks modes (%d) or deleted syntax (%d)", tc.k, modes, deleted)
			}
		})
	}
}

func contains(use []requirement.Element, e requirement.Element) bool {
	for _, u := range use {
		if u == e {
			return true
		}
	}
	return false
}

func stageName(k int) string { return fmt.Sprintf("stage %d", k) }
