package oracle_test

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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
	header := []string{"input", "jsdoc", "closure", "jsduck", "typescript"}
	if !slices.Equal(records[0], header) {
		t.Fatalf("%s: header %v, want %v", path, records[0], header)
	}
	want := map[string]requirement.Verdicts{}
	for _, rec := range records[1:] {
		if _, dup := want[rec[0]]; dup {
			t.Fatalf("%s: duplicate input %q", path, rec[0])
		}
		var v requirement.Verdicts
		for _, d := range stage.Dialects {
			switch rec[1+int(d)] {
			case "1":
				v[d] = true
			case "0":
				v[d] = false
			default:
				t.Fatalf("%s: verdict %q of %q is neither 0 nor 1", path, rec[1+int(d)], rec[0])
			}
		}
		want[rec[0]] = v
	}
	return want
}

func TestServers_shouldReproduceTheFeasibilityVerdicts(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the oracle servers")
	}

	// setup
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir, runtime(t))
	if err != nil {
		t.Fatal(err)
	}
	// feasibility.tsv holds the verdicts recorded in oracle-feasibility.md 4.1.
	// extra.tsv holds inputs that only one part of an acceptance rule rejects,
	// so that the test fails if that part is dropped: TypeScript stops at "}"
	// without a diagnostic (full-coverage check), Closure only warns on
	// "Array.<" (warnings count as rejection), and an input containing "*/"
	// would let Closure judge a different annotation (DR-087).
	want := readVerdicts(t, "testdata/feasibility.tsv")
	for input, v := range readVerdicts(t, "testdata/extra.tsv") {
		if _, dup := want[input]; dup {
			t.Fatalf("extra.tsv repeats %q", input)
		}
		want[input] = v
	}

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

// testWriter logs a server's diagnostics in the test output.
type testWriter struct{ t *testing.T }

func (w *testWriter) Write(p []byte) (int, error) {
	w.t.Log(string(p))
	return len(p), nil
}

func runtime(t *testing.T) oracle.Runtime {
	return oracle.Runtime{
		Env:     []string{"PATH=" + os.Getenv("PATH")},
		Stderr:  &testWriter{t},
		Timeout: 30 * time.Second,
	}
}

func TestCatharsis_shouldRejectInputsItFailsOnLikeJSDoc(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts an oracle server")
	}

	// setup
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	p, err := oracle.Start(oracle.Specs(dir, runtime(t))[stage.JSDoc])
	if err != nil {
		t.Fatal(err)
	}

	// execute: catharsis throws a TypeError of its own on this input.
	accepted, err := p.Ask("function(...")

	// assert
	if err != nil || accepted {
		t.Errorf("want (false, nil), got (%v, %v)", accepted, err)
	}

	// teardown
	_ = p.Close()
}
