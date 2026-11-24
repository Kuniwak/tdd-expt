// Command hostversions prints, checks and counts the versions of the host's
// Node, JDK and Ruby, on which the oracles run (formal-plan.md 3.6,
// assumptions-goal2.md G41, G136, G137).
//
//	hostversions                          the line for docs/freeze.md
//	hostversions -check <freeze.md>       exit 1 when the host differs from it
//	hostversions -count <freeze.md> <record dir>...
//	                                      the records that differ, no groups
//
// -check compares nothing when freeze.md does not exist, before the fixing
// before the pilot b writes the line, and says so (G137). It exits 2 on any
// other error, also when freeze.md has more than one line of the versions.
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
	if len(args) == 0 {
		fmt.Fprintln(w, hostver.Line(versions()))
		return 0
	}
	if args[0] == "-check" && len(args) == 2 {
		return check(w, args[1], versions())
	}
	if args[0] == "-count" && len(args) >= 2 {
		return count(w, args[1], args[2:])
	}
	fmt.Fprintln(w, "usage: hostversions [-check <freeze.md> | -count <freeze.md> <record dir>...]")
	return 2
}

// check compares the host's versions with the freeze record.
func check(w io.Writer, freeze string, got map[string]string) int {
	c, err := hostver.Compare(freeze, got)
	if err != nil {
		fmt.Fprintln(w, "hostversions:", err)
		return 2
	}
	if !c.Compared {
		fmt.Fprintf(w, "host versions not compared: no %s before the fixing before the pilot b (G137)\n", freeze)
		return 0
	}
	if len(c.Differ) > 0 {
		fmt.Fprintf(w, "host versions differ from %s: %s\n", freeze, strings.Join(c.Differ, " "))
		return 1
	}
	return 0
}

// count counts the records whose host versions differ from the freeze
// record, without the groups.
func count(w io.Writer, freeze string, dirs []string) int {
	want, err := hostver.Frozen(freeze)
	if err != nil {
		fmt.Fprintln(w, "hostversions:", err)
		return 2
	}
	c := hostver.CountRecords(want, dirs)
	fmt.Fprintf(w, "records whose host versions differ from the freeze record: %d of %d (unreadable %d), in %d pairs\n", c.Differ, c.Records, c.Unreadable, c.Pairs)
	return 0
}
