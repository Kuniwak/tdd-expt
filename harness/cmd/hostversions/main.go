// Command hostversions prints, checks and counts the versions of the host's
// Node, JDK and Ruby, on which the oracles run (formal-plan.md 3.6,
// assumptions-goal2.md G41, G136, G137).
//
//	hostversions                          the line for docs/freeze.md
//	hostversions -check <freeze.md>       exit 1 when the host differs from it
//	hostversions -count <freeze.md> <record dir>...
//	                                      the records that differ, no groups
//
// -check compares nothing before the freeze, when freeze.md does not exist,
// and says so (G137). It exits 2 on any other error.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/hostver"
)

func main() {
	os.Exit(run(os.Stdout, os.Args[1:], hostver.Versions))
}

func run(w io.Writer, args []string, versions func() map[string]string) int {
	switch {
	case len(args) == 0:
		fmt.Fprintln(w, hostver.Line(versions()))
		return 0
	case args[0] == "-check" && len(args) == 2:
		c, err := hostver.Compare(args[1], versions())
		if err != nil {
			fmt.Fprintln(w, "hostversions:", err)
			return 2
		}
		if !c.Compared {
			fmt.Fprintf(w, "host versions not compared: no %s before the freeze (G137)\n", args[1])
			return 0
		}
		if len(c.Differ) > 0 {
			fmt.Fprintf(w, "host versions differ from %s: %s\n", args[1], strings.Join(c.Differ, " "))
			return 1
		}
		return 0
	case args[0] == "-count" && len(args) >= 2:
		want, err := hostver.Frozen(args[1])
		if err != nil {
			fmt.Fprintln(w, "hostversions:", err)
			return 2
		}
		c := hostver.CountRecords(want, args[2:])
		fmt.Fprintf(w, "records whose host versions differ from the freeze record: %d of %d (unreadable %d), in %d pairs\n", c.Differ, c.Records, c.Unreadable, c.Pairs)
		return 0
	}
	fmt.Fprintln(w, "usage: hostversions [-check <freeze.md> | -count <freeze.md> <record dir>...]")
	return 2
}
