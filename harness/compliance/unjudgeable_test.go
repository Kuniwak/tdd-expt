package compliance_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func TestUnjudgeable(t *testing.T) {
	testCases := map[string]struct {
		pj   string
		want bool
	}{
		"vitest script":                  {`{"scripts":{"test":"vitest run"}}`, false},
		"node --test script":             {`{"scripts":{"test":"node --test"}}`, false},
		"jest script":                    {`{"scripts":{"test":"jest"}}`, true},
		"no script, jest dependency":     {`{"devDependencies":{"jest":"^30"}}`, true},
		"no script, ts-jest dependency":  {`{"devDependencies":{"jest-environment-node":"^30"}}`, true},
		"no script, vitest dependency":   {`{"devDependencies":{"vitest":"5.1.1"}}`, false},
		"vitest script, jest dependency": {`{"scripts":{"test":"vitest run"},"devDependencies":{"jest":"^30"}}`, false},
		"no package.json content":        {`{}`, false},
		"npm init placeholder":           {`{"scripts":{"test":"echo \"Error: no test specified\" && exit 1"}}`, false},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			if got := compliance.Unjudgeable([]byte(tc.pj)); got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}
