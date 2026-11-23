// Command missing prints, pooled over both groups and every accepted pair
// of a runs directory, how many stage ends the tools after the trials could
// not measure (formal-plan.md 2.6, assumptions G56 and G64): the stage-end
// disagreement rate and the residual defect rate (cmd/stageend), the
// subject's own tests (cmd/subjecttests) and the counterexamples written
// into the body (cmd/overfit). It prints no pair and no group, so its
// output may be read after the pilot.
//
// Usage: missing <runs dir>
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/missing"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: missing <runs dir>")
		os.Exit(2)
	}
	c, err := missing.Runs(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Print(c.Format())
}
