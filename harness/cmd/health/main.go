// Command health checks trial records for harness faults (formal-plan.md 3.2).
package main

import (
	"fmt"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/health"
)

func main() {
	bad := 0
	for _, dir := range os.Args[1:] {
		failed := health.Check(dir)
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
