// Package hostver reads the versions of the host's Node, JDK and Ruby, on
// which the oracles run outside the images (formal-plan.md 3.6,
// assumptions-goal2.md G41).
package hostver

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

// Versions returns the version output of the host tools the oracles run on.
func Versions() map[string]string {
	out := map[string]string{}
	for name, args := range map[string][]string{"node": {"--version"}, "java": {"-version"}, "ruby": {"--version"}} {
		b, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			out[name] = "error: " + err.Error()
			continue
		}
		out[name] = strings.TrimSpace(string(b))
	}
	return out
}

// prefix starts the line of the versions in the freeze record
// (docs/freeze.md).
const prefix = "host-versions: "

// Line returns the line of the versions for the freeze record: the prefix
// and the versions as one line of JSON, which host-versions.json holds too.
func Line(v map[string]string) string {
	b, _ := json.Marshal(v) // a map of strings always marshals
	return prefix + string(b)
}

// Comparison is the host's versions against the freeze record.
type Comparison struct {
	// Compared is false without a record, before the fixing before the
	// pilot b writes it (G137).
	Compared bool
	// Differ names the tools whose versions differ, sorted.
	Differ []string
}

// Compare compares the versions got with the line of the freeze record at
// path. Without the record, before the fixing before the pilot b, it
// compares nothing (G137); a record without exactly one readable line is an
// error.
func Compare(path string, got map[string]string) (Comparison, error) {
	want, err := Frozen(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Comparison{}, nil
	}
	if err != nil {
		return Comparison{}, err
	}
	return Comparison{Compared: true, Differ: differ(want, got)}, nil
}

// Frozen returns the versions of the freeze record at path, which has
// exactly one line of them: the fixing before the pilot b writes it, and
// the freeze checks it (G137).
func Frozen(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(l, prefix); ok {
			lines = append(lines, rest)
		}
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%s: no line starting with %q", path, prefix)
	}
	if len(lines) > 1 {
		return nil, fmt.Errorf("%s: %d lines starting with %q, want one", path, len(lines), prefix)
	}
	var want map[string]string
	if err := json.Unmarshal([]byte(lines[0]), &want); err != nil {
		return nil, fmt.Errorf("%s: the line of the host versions: %w", path, err)
	}
	return want, nil
}

// differ names the tools whose versions differ between want and got, sorted.
func differ(want, got map[string]string) []string {
	var out []string
	for name := range want {
		if v, ok := got[name]; !ok || v != want[name] {
			out = append(out, name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ChangedLine is what scripts/pairs.sh writes to pairs.log after
// "pair <n> attempt <k>: " when the host's versions differ from the freeze
// record after the attempt, followed by the tools that differ (G136).
const ChangedLine = "host versions differ after the attempt: "

var changedLine = regexp.MustCompile(`pair (\d+) attempt (\d+): ` + regexp.QuoteMeta(ChangedLine))

// Changed counts, without the groups, the attempts after which the host's
// versions differed from the freeze record, and how many of the accepted
// pairs were accepted at such an attempt.
type Changed struct {
	// Accepted is the number of accepted pairs; Changed those of them whose
	// accepted attempt had the host change.
	Accepted, Changed int
	// Attempts counts every attempt with the line, accepted or not.
	Attempts int
}

// CountChanged reads pairs.log and done.txt of a runs directory.
func CountChanged(log, done io.Reader) (Changed, error) {
	changed := map[string]bool{}
	var c Changed
	sc := bufio.NewScanner(log)
	for sc.Scan() {
		if m := changedLine.FindStringSubmatch(sc.Text()); m != nil {
			changed[m[1]+" attempt"+m[2]] = true
			c.Attempts++
		}
	}
	if err := sc.Err(); err != nil {
		return Changed{}, err
	}
	sc = bufio.NewScanner(done)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		if len(f) != 3 {
			return Changed{}, fmt.Errorf("malformed done.txt line %q", sc.Text())
		}
		c.Accepted++
		if changed[f[0]+" "+f[2]] {
			c.Changed++
		}
	}
	return c, sc.Err()
}
