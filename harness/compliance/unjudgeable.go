package compliance

import (
	"encoding/json"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/replay"
)

// otherRunners are test runners other than node:test and vitest, recognized
// in package.json dependencies (assumptions-goal2.md G27).
var otherRunners = []string{"jest", "mocha", "ava", "tap", "uvu", "jasmine", "karma", "zora", "@japa/runner"}

// Unjudgeable reports whether a trial's final package.json points to a test
// runner other than node:test and vitest, in its test script or in its
// dependencies (DR-099).
func Unjudgeable(packageJSON []byte) bool {
	var pj struct {
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(packageJSON, &pj) != nil {
		return false
	}
	switch replay.Detect(pj.Scripts["test"]) {
	case replay.Unsupported:
		return true
	case replay.NodeTest, replay.Vitest:
		return false
	}
	for _, deps := range []map[string]string{pj.Dependencies, pj.DevDependencies} {
		for name := range deps {
			for _, r := range otherRunners {
				if name == r || strings.HasPrefix(name, r+"-") && r == "jest" {
					return true
				}
			}
		}
	}
	return false
}
