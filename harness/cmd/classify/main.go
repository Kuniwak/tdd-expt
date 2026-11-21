// Command classify prints the fault class of a trial record (formal-plan.md 3.6).
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/fault"
)

func main() {
	class, reason := fault.Classify(os.Args[1])
	fmt.Printf("%s %s\n", map[fault.Class]string{fault.None: "none", fault.AgentSide: "agent", fault.HarnessSide: "harness"}[class], reason)
}
