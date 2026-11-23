// Package layout finds the trial records of an attempt directory of a runs
// directory (runs/pair<N>/attempt<M>), so that the tools after the trials
// do not build the record paths from the group labels themselves.
//
// Two layouts are read (DR-109, decision 2):
//   - the old one, before DR-109: the records are named T and C;
//   - the new one: the records have random names that do not tell the
//     group, and the attempt directory's groups.tsv (GroupsFile) maps each
//     name to its group. Only runtrial, the analysis and the gate read it.
package layout

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// GroupsFile is the file of an attempt directory, in the new layout, that
// maps the record names to the groups: lines "<name>\t<T or C>".
const GroupsFile = "groups.tsv"

// Trial is a trial record and the group it was assigned to.
type Trial struct {
	Group, Dir string
}

// ParseGroups reads a groups file: a map from record name to group. An
// error does not quote the line, which would show a group.
func ParseGroups(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		if sc.Text() == "" {
			continue
		}
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 2 || (f[1] != "T" && f[1] != "C") || !isName(f[0]) {
			return nil, fmt.Errorf("layout: groups file line %d malformed", n)
		}
		if _, ok := out[f[0]]; ok {
			return nil, fmt.Errorf("layout: groups file line %d repeats a record name", n)
		}
		out[f[0]] = f[1]
	}
	return out, sc.Err()
}

// isName reports whether s is a single path element.
func isName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, `/\`)
}

// readGroups reads the groups file of an attempt directory; nil without
// error for the old layout (no groups file). It requires one trial of each
// group.
func readGroups(attempt string) (map[string]string, error) {
	f, err := os.Open(filepath.Join(attempt, GroupsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m, err := ParseGroups(f)
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, g := range m {
		count[g]++
	}
	if len(m) != 2 || count["T"] != 1 || count["C"] != 1 {
		return nil, fmt.Errorf("layout: %s of %s does not name one trial of each group", GroupsFile, filepath.Base(attempt))
	}
	return m, nil
}

// Groups returns both trial records of an attempt directory with their
// groups, T first. Only the analysis and the gate read the groups; the other
// tools use Records.
func Groups(attempt string) ([]Trial, error) {
	m, err := readGroups(attempt)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return []Trial{{"T", filepath.Join(attempt, "T")}, {"C", filepath.Join(attempt, "C")}}, nil
	}
	var out []Trial
	for _, g := range []string{"T", "C"} {
		for name, gn := range m {
			if gn == g {
				out = append(out, Trial{g, filepath.Join(attempt, name)})
			}
		}
	}
	return out, nil
}

// Records returns both trial records of an attempt directory, without their
// groups: T and C in the old layout, the record names in sorted order (which
// does not tell the group) in the new one.
func Records(attempt string) ([]string, error) {
	m, err := readGroups(attempt)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return []string{filepath.Join(attempt, "T"), filepath.Join(attempt, "C")}, nil
	}
	var out []string
	for name := range m {
		out = append(out, filepath.Join(attempt, name))
	}
	sort.Strings(out)
	return out, nil
}

// GroupOf returns the group of a record from a groups file: the group of the
// record's base name. runtrial takes its group this way, so that the group
// is not on its command line.
func GroupOf(groupsFile, record string) (string, error) {
	f, err := os.Open(groupsFile)
	if err != nil {
		return "", err
	}
	defer f.Close()
	m, err := ParseGroups(f)
	if err != nil {
		return "", err
	}
	g, ok := m[filepath.Base(filepath.Clean(record))]
	if !ok {
		return "", fmt.Errorf("layout: the record is not in the groups file")
	}
	return g, nil
}

// Attempt is the attempt directory of an accepted pair.
func Attempt(runs, pair, attempt string) string {
	return filepath.Join(runs, "pair"+pair, attempt)
}
