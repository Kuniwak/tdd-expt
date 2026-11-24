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
	"time"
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

// addedPrefix starts a line of versions added to the freeze record when
// the host's versions changed during the main experiment and could not be
// restored (DR-121): the time it was added (RFC 3339, UTC) and the versions.
const addedPrefix = "host-versions-added: "

// AddedLine returns the line of versions added at the time.
func AddedLine(at time.Time, v map[string]string) string {
	b, _ := json.Marshal(v) // a map of strings always marshals
	return addedPrefix + at.UTC().Format(time.RFC3339) + " " + string(b)
}

// AddedLines returns the line of versions added at the time and, on the
// next line, the reason they were added (G144): text after the versions on
// their own line would not be read as JSON. The reason must be one line of
// text that does not start like a line of versions.
func AddedLines(at time.Time, v map[string]string, reason string) (string, error) {
	switch {
	case strings.TrimSpace(reason) == "":
		return "", errors.New("hostver: no reason for the added versions")
	case strings.ContainsAny(reason, "\r\n"):
		return "", errors.New("hostver: the reason for the added versions is more than one line")
	case strings.HasPrefix(reason, prefix) || strings.HasPrefix(reason, addedPrefix):
		return "", fmt.Errorf("hostver: the reason for the added versions starts like a line of versions: %q", reason)
	}
	return AddedLine(at, v) + "\n" + reason, nil
}

// Version is one set of versions of the freeze record: the frozen line,
// with a zero At, or a line added at At (DR-121).
type Version struct {
	At       time.Time
	Versions map[string]string
}

// Record returns the versions of the freeze record at path in their order:
// its one frozen line (G137), then the lines added to it, which must be in
// the order of their times (DR-121).
func Record(path string) ([]Version, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var frozen []Version
	var added []Version
	for _, l := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(l, prefix); ok {
			var v map[string]string
			if err := json.Unmarshal([]byte(rest), &v); err != nil {
				return nil, fmt.Errorf("%s: the line of the host versions: %w", path, err)
			}
			frozen = append(frozen, Version{Versions: v})
			continue
		}
		if rest, ok := strings.CutPrefix(l, addedPrefix); ok {
			v, err := parseAdded(rest)
			if err != nil {
				return nil, fmt.Errorf("%s: a line of added host versions: %w", path, err)
			}
			if len(added) > 0 && !v.At.After(added[len(added)-1].At) {
				return nil, fmt.Errorf("%s: added host versions of %s after those of %s", path, v.At.Format(time.RFC3339), added[len(added)-1].At.Format(time.RFC3339))
			}
			added = append(added, v)
		}
	}
	if len(frozen) == 0 {
		return nil, fmt.Errorf("%s: no line starting with %q", path, prefix)
	}
	if len(frozen) > 1 {
		return nil, fmt.Errorf("%s: %d lines starting with %q, want one; add versions with %q (DR-121)", path, len(frozen), prefix, addedPrefix)
	}
	return append(frozen, added...), nil
}

func parseAdded(rest string) (Version, error) {
	at, js, ok := strings.Cut(rest, " ")
	if !ok {
		return Version{}, errors.New("no versions after the time")
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return Version{}, err
	}
	var v map[string]string
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		return Version{}, err
	}
	return Version{At: t, Versions: v}, nil
}

// Frozen returns the versions the host must have: those added last to the
// freeze record at path, or its frozen line when none was added (G137,
// DR-121).
func Frozen(path string) (map[string]string, error) {
	r, err := Record(path)
	if err != nil {
		return nil, err
	}
	return r[len(r)-1].Versions, nil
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

var faultsLine = regexp.MustCompile(`^(\S+) pair (\d+) attempt (\d+): faults=`)

// Changed counts, without the groups, the attempts after which the host's
// versions differed from the freeze record, how many of the accepted pairs
// were accepted at such an attempt, and the accepted pairs by the versions
// of the freeze record they ran on.
type Changed struct {
	// Accepted is the number of accepted pairs; Changed those of them whose
	// accepted attempt had the host change.
	Accepted, Changed int
	// Attempts counts every attempt with the line, accepted or not.
	Attempts int
	// ByVersion counts the accepted pairs by the versions of the record in
	// effect when their accepted attempt ended (DR-121), in the order of
	// the record; nil without a record.
	ByVersion []int
}

// CountChanged reads pairs.log and done.txt of a runs directory, and the
// versions of the freeze record (nil when there is none). Versions are
// added only while pairs.sh is stopped, so an attempt ran on the versions
// in effect when it ended, unless it has the line of a change.
func CountChanged(log, done io.Reader, versions []Version) (Changed, error) {
	changed := map[string]bool{}
	ended := map[string]time.Time{}
	var c Changed
	sc := bufio.NewScanner(log)
	for sc.Scan() {
		if m := changedLine.FindStringSubmatch(sc.Text()); m != nil {
			changed[m[1]+" attempt"+m[2]] = true
			c.Attempts++
		}
		if m := faultsLine.FindStringSubmatch(sc.Text()); m != nil {
			t, err := time.Parse(time.RFC3339, m[1])
			if err != nil {
				return Changed{}, fmt.Errorf("pairs.log: %w", err)
			}
			ended[m[2]+" attempt"+m[3]] = t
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
		if versions != nil {
			if c.ByVersion == nil {
				c.ByVersion = make([]int, len(versions))
			}
			end, ok := ended[f[0]+" "+f[2]]
			if !ok {
				return Changed{}, fmt.Errorf("pairs.log has no faults line of the accepted pair %s %s", f[0], f[2])
			}
			c.ByVersion[inEffect(versions, end)]++
		}
	}
	return c, sc.Err()
}

// inEffect is the index of the versions in effect at the time: the last
// added at or before it, or the frozen line.
func inEffect(versions []Version, t time.Time) int {
	i := 0
	for j, v := range versions {
		if j > 0 && !v.At.After(t) {
			i = j
		}
	}
	return i
}
