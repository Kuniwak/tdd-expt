// Command classify prints the fault class of a trial record and its reason
// (formal-plan.md 3.6), without anything that tells the record's group, so
// that a harness fault can be looked into while the pilot stays blinded
// (formal-plan.md 3.1, assumption G42).
package main

import (
	"fmt"
	"os"
	"regexp"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/fault"
)

func main() {
	fmt.Println(report(os.Args[1]))
}

var (
	// recordPath matches the path of a trial record in any form: its last
	// element is T or C (the layout before DR-109) or a random record name.
	recordPath = regexp.MustCompile(`[^\s'"=:]*pair[^/\s]+/[^/\s]+/(?:[TC]|[0-9a-f]{12})\b`)
	// baseline matches the file of a group's probe baseline, which errors
	// of runtrial named before they were blinded.
	baseline = regexp.MustCompile(`probe-baseline-[TC]\.json`)
)

// report is the line classify prints for a record: its fault class and the
// reason, with the record's path replaced by <record> and the group of a
// probe baseline by <group>.
func report(dir string) string {
	class, reason := fault.Classify(dir)
	reason = recordPath.ReplaceAllString(blind.Scrub(reason, dir), "<record>")
	reason = baseline.ReplaceAllString(reason, "probe-baseline-<group>.json")
	return fmt.Sprintf("%s %s", map[fault.Class]string{fault.None: "none", fault.AgentSide: "agent", fault.HarnessSide: "harness"}[class], reason)
}
