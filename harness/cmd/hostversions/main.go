// Command hostversions prints, checks and counts the versions of the host's
// Node, JDK and Ruby, on which the oracles run (formal-plan.md 3.6,
// assumptions-goal2.md G41, G136, G137).
//
//	hostversions                          the line for docs/freeze.md
//	hostversions -check <freeze.md>       exit 1 when the host differs from it
//	hostversions -count <runs dir>        the accepted pairs after whose
//	                                      attempt the host differed, no groups
//
// -check compares nothing when freeze.md does not exist, before the fixing
// before the pilot b writes the line, and says so (G137). It exits 2 on any
// other error, also when freeze.md has more than one line of the versions.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	if args[0] == "-count" && len(args) == 2 {
		return count(w, args[1])
	}
	fmt.Fprintln(w, "usage: hostversions [-check <freeze.md> | -count <runs dir>]")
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

// count counts, from pairs.log and done.txt of the runs directory, the
// accepted pairs after whose attempt the host's versions differed from the
// freeze record, without the groups (G136).
func count(w io.Writer, runs string) int {
	c, err := countChanged(runs)
	if err != nil {
		fmt.Fprintln(w, "hostversions:", err)
		return 2
	}
	fmt.Fprintf(w, "accepted pairs whose host versions differed after their attempt: %d of %d (attempts with the difference: %d)\n", c.Changed, c.Accepted, c.Attempts)
	return 0
}

func countChanged(runs string) (hostver.Changed, error) {
	log, err := os.Open(filepath.Join(runs, "pairs.log"))
	if err != nil {
		return hostver.Changed{}, err
	}
	defer log.Close()
	done, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return hostver.Changed{}, err
	}
	defer done.Close()
	return hostver.CountChanged(log, done)
}
