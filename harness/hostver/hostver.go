// Package hostver reads the versions of the host's Node, JDK and Ruby, on
// which the oracles run outside the images (formal-plan.md 3.6,
// assumptions-goal2.md G41).
package hostver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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

// Count is how many trial records have host versions that differ from the
// freeze record, without the groups.
type Count struct {
	Records int
	// Differ counts the records whose versions differ; Unreadable those
	// without a readable host-versions.json.
	Differ     int
	Unreadable int
	// Pairs counts the pairs with a record that differs or is unreadable.
	Pairs int
}

// CountRecords compares the host-versions.json of the records, which are
// <runs>/pair<n>/attempt<k>/<name>, with the versions want.
func CountRecords(want map[string]string, dirs []string) Count {
	c := Count{Records: len(dirs)}
	pairs := map[string]bool{}
	for _, d := range dirs {
		pair := filepath.Dir(filepath.Dir(d))
		b, err := os.ReadFile(filepath.Join(d, "host-versions.json"))
		var got map[string]string
		if err == nil {
			err = json.Unmarshal(b, &got)
		}
		if err != nil {
			c.Unreadable++
			pairs[pair] = true
			continue
		}
		if len(differ(want, got)) > 0 {
			c.Differ++
			pairs[pair] = true
		}
	}
	c.Pairs = len(pairs)
	return c
}
