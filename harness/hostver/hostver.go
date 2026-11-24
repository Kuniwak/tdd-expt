// Package hostver reads the versions of the host's Node, JDK and Ruby, on
// which the oracles run outside the images (formal-plan.md 3.6,
// assumptions-goal2.md G41).
package hostver

import (
	"os/exec"
	"strings"
)

// Versions returns the version output of the host tools the oracles run on.
func Versions() map[string]string {
	out := map[string]string{}
	for name, args := range map[string][]string{"node": {"--version"}, "java": {"-version"}, "ruby": {"--version"}} {
		b, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			out[name] = "error: " + err.Error()
			continue
		}
		out[name] = strings.TrimSpace(string(b))
	}
	return out
}
