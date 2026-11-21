package fault_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/fault"
)

func TestClassify(t *testing.T) {
	testCases := map[string]struct {
		summary string // "" means no summary file
		want    fault.Class
	}{
		"no summary (crash or power loss)": {summary: "", want: fault.HarnessSide},
		"harness error":                    {summary: `{"summary":{"Outcome":0},"error":"oracles: read: EOF"}`, want: fault.HarnessSide},
		"truncated":                        {summary: `{"summary":{"Outcome":1},"error":""}`, want: fault.AgentSide},
		"completed":                        {summary: `{"summary":{"Outcome":0},"error":""}`, want: fault.None},
		"malformed":                        {summary: `{`, want: fault.HarnessSide},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			dir := t.TempDir()
			if tc.summary != "" {
				if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(tc.summary), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// execute
			got, _ := fault.Classify(dir)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
