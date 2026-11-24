// Command hostversions prints, checks and counts the versions of the host's
// Node, JDK and Ruby, on which the oracles run (formal-plan.md 3.6,
// assumptions-goal2.md G41, G136, G137).
//
//	hostversions                          the line for docs/freeze.md
//	hostversions -check <freeze.md>       exit 1 when the host differs from it
//	hostversions -add <reason>            the line of versions to add to
//	                                      docs/freeze.md (DR-121) and the
//	                                      reason, one line, on the next line
//	hostversions -count <freeze.md> <runs dir>
//	                                      the accepted pairs after whose
//	                                      attempt the host differed, and by
//	                                      the versions of freeze.md; no groups
//
// Errors and the usage go to the standard error, so that nothing but the
// two lines of -add reaches docs/freeze.md when its output is appended.
//
// -check compares nothing when freeze.md does not exist, before the fixing
// before the pilot b writes the line, and says so (G137). It exits 2 on any
// other error, also when freeze.md has more than one frozen line of the
// versions. Versions added to freeze.md (DR-121) replace the frozen ones for
// -check from then on.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/hostver"
)

// now is the time of an added line; a variable for the tests.
var now = time.Now

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:], hostver.Versions))
}

func run(w, ew io.Writer, args []string, versions func() map[string]string) int {
	if len(args) == 0 {
		fmt.Fprintln(w, hostver.Line(versions()))
		return 0
	}
	if args[0] == "-check" && len(args) == 2 {
		return check(w, ew, args[1], versions())
	}
	if args[0] == "-add" && len(args) == 2 {
		lines, err := hostver.AddedLines(now(), versions(), args[1])
		if err != nil {
			fmt.Fprintln(ew, "hostversions:", err)
			return 2
		}
		fmt.Fprintln(w, lines)
		return 0
	}
	if args[0] == "-count" && len(args) == 3 {
		return count(w, ew, args[1], args[2])
	}
	fmt.Fprintln(ew, "usage: hostversions [-check <freeze.md> | -add <reason> | -count <freeze.md> <runs dir>]")
	return 2
}

// check compares the host's versions with the freeze record.
func check(w, ew io.Writer, freeze string, got map[string]string) int {
	c, err := hostver.Compare(freeze, got)
	if err != nil {
		fmt.Fprintln(ew, "hostversions:", err)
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
// freeze record (G136), and the accepted pairs by the versions of the
// record they ran on (DR-121), without the groups. Without the record,
// before the fixing before the pilot b, there are no versions (G137).
func count(w, ew io.Writer, freeze, runs string) int {
	versions, err := hostver.Record(freeze)
	if errors.Is(err, fs.ErrNotExist) {
		versions, err = nil, nil
	}
	if err != nil {
		fmt.Fprintln(ew, "hostversions:", err)
		return 2
	}
	c, err := countChanged(runs, versions)
	if err != nil {
		fmt.Fprintln(ew, "hostversions:", err)
		return 2
	}
	fmt.Fprintf(w, "accepted pairs whose host versions differed after their attempt: %d of %d (attempts with the difference: %d)\n", c.Changed, c.Accepted, c.Attempts)
	if versions == nil {
		fmt.Fprintln(w, "accepted pairs by host versions: no freeze record")
		return 0
	}
	var by []string
	for i, v := range versions {
		name := "frozen"
		if i > 0 {
			name = "added at " + v.At.UTC().Format(time.RFC3339)
		}
		by = append(by, fmt.Sprintf("%s %d", name, c.ByVersion[i]))
	}
	fmt.Fprintf(w, "accepted pairs by host versions: %s\n", strings.Join(by, ", "))
	return 0
}

func countChanged(runs string, versions []hostver.Version) (hostver.Changed, error) {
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
	return hostver.CountChanged(log, done, versions)
}
