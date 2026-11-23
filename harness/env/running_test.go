package env_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

func TestRunning_shouldCheckEveryContainerOfTheTrial(t *testing.T) {
	testCases := map[string]struct {
		out     string
		err     error
		wantErr string // "" for no error
	}{
		"all running":          {out: "true\ntrue\ntrue\n"},
		"the netguard stopped": {out: "false\ntrue\ntrue\n", wantErr: "netguard"},
		"the proxy stopped":    {out: "true\nfalse\ntrue\n", wantErr: "proxy"},
		"the agent stopped":    {out: "true\ntrue\nfalse\n", wantErr: "agent"},
		"a container is gone":  {out: "true\ntrue\n", err: errors.New("no such object"), wantErr: "no such object"},
		"a short answer":       {out: "true\ntrue\n", wantErr: "containers"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			var args []string
			tr := &env.Trial{Net: "tx-n", Proxy: "tx-p", Agent: "tx-a", Docker: func(a ...string) (string, error) {
				args = a
				return tc.out, tc.err
			}}

			// execute
			err := tr.Running()

			// assert
			if !slices.Equal(args, []string{"inspect", "-f", "{{.State.Running}}", "tx-n", "tx-p", "tx-a"}) {
				t.Errorf("unexpected docker arguments %q", args)
			}
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("want an error with %q, got %v", tc.wantErr, err)
			}
		})
	}
}
