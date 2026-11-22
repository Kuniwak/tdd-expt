package replay

import (
	"regexp"
	"slices"
	"sort"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

var codeFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

// Events turns a trial's observations, in snapshot order, into compliance
// events (formal-plan.md 1.12, DR-090):
//   - a test change when a changed file is one the framework reported tests
//     in, or when the set of test cases changed;
//   - a body change when a changed code file is not a test file;
//   - a run, green or not, for every judged snapshot with tests.
//
// Snapshots that are not judged (inconsistent runs) give no run event.
func Events(obs []Observation) []compliance.Event {
	var events []compliance.Event
	var prev []string
	testFiles := map[string]bool{}
	for _, o := range obs {
		for _, f := range o.TestFiles {
			testFiles[f] = true
		}
		names := make([]string, 0, len(o.Tests))
		for n := range o.Tests {
			names = append(names, n)
		}
		sort.Strings(names)
		testChanged := !slices.Equal(names, prev)
		bodyChanged := false
		for _, p := range o.Changed {
			if testFiles[p] {
				testChanged = true
			} else if codeFile.MatchString(p) {
				bodyChanged = true
			}
		}
		if testChanged {
			events = append(events, compliance.Event{Kind: compliance.TestChange, Tests: names})
		}
		if bodyChanged {
			events = append(events, compliance.Event{Kind: compliance.BodyChange})
		}
		if o.Consistent && len(o.Tests) > 0 {
			events = append(events, compliance.Event{Kind: compliance.Run, Green: o.Green()})
		}
		prev = names
	}
	return events
}
