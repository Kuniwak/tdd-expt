package oracle_test

import (
	"encoding/csv"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// readVerdicts reads a TSV of inputs and the verdicts of the four oracles.
func readVerdicts(t *testing.T, path string) map[string]requirement.Verdicts {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]requirement.Verdicts{}
	for _, rec := range records[1:] {
		var v requirement.Verdicts
		for _, d := range stage.Dialects {
			v[d] = rec[1+int(d)] == "1"
		}
		want[rec[0]] = v
	}
	return want
}

func TestServers_shouldReproduceTheFeasibilityVerdicts(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the oracle servers")
	}

	// setup
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	// feasibility.tsv holds the verdicts recorded in oracle-feasibility.md 4.1.
	// extra.tsv holds inputs that only one part of an acceptance rule rejects,
	// so that the test fails if that part is dropped: TypeScript stops at "}"
	// without a diagnostic (full-coverage check), and Closure only warns on
	// "Array.<" (warnings count as rejection).
	want := readVerdicts(t, "testdata/feasibility.tsv")
	maps.Copy(want, readVerdicts(t, "testdata/extra.tsv"))

	for input, w := range want {
		t.Run(input, func(t *testing.T) {
			// execute
			got, err := servers.Asks().Judge(input)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got != w {
				t.Errorf("want %v, got %v", w, got)
			}
		})
	}

	// teardown
	if err := servers.Close(); err != nil {
		t.Error(err)
	}
}
