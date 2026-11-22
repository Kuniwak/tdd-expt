// Command health checks trial records for harness faults (formal-plan.md 3.2)
// and prints notes that do not redo the pair (health.Inspect).
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/health"
)

func main() {
	bad := 0
	for _, dir := range os.Args[1:] {
		failed, notes := health.Inspect(dir)
		for _, n := range notes {
			fmt.Printf("NOTE %s: %s\n", dir, n)
		}
		if len(failed) == 0 {
			fmt.Printf("OK   %s\n", dir)
			continue
		}
		bad++
		fmt.Printf("FAIL %s\n", dir)
		for _, f := range failed {
			fmt.Printf("     %s\n", f)
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}
