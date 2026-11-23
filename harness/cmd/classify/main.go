// Command classify prints the fault class of a trial record (formal-plan.md 3.6).
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/fault"
)

func main() {
	fmt.Println(report(os.Args[1]))
}

// report is the line classify prints for a record: its fault class and the
// reason.
func report(dir string) string {
	class, reason := fault.Classify(dir)
	return fmt.Sprintf("%s %s", map[fault.Class]string{fault.None: "none", fault.AgentSide: "agent", fault.HarnessSide: "harness"}[class], reason)
}
