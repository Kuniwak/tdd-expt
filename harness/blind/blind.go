// Package blind keeps the group of a trial record out of what the tools
// after the trials print (assumption G42): a record is named by its pair
// and attempt only, and its path, whose last element is T or C, is taken
// out of error messages.
package blind

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var record = regexp.MustCompile(`(?:^|/)pair([^/]+)/([^/]+)/[TC]$`)

// Label names a record by pair and attempt ("pair 12 attempt2"), or "a
// record" when its path is not runs/pair<N>/<attempt>/<group>.
func Label(rec string) string {
	m := record.FindStringSubmatch(filepath.ToSlash(filepath.Clean(rec)))
	if m == nil {
		return "a record"
	}
	return "pair " + m[1] + " " + m[2]
}

// Scrub replaces the record's path in msg by "<record>": as written,
// cleaned and absolute, the longest first.
func Scrub(msg, rec string) string {
	forms := []string{strings.TrimSuffix(rec, "/"), filepath.Clean(rec)}
	if abs, err := filepath.Abs(rec); err == nil {
		forms = append(forms, abs)
	}
	sort.Slice(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	for _, f := range forms {
		if f != "" && f != "." {
			msg = strings.ReplaceAll(msg, f, "<record>")
		}
	}
	return msg
}

// Error labels and scrubs an error about a record.
func Error(rec string, err error) error {
	return fmt.Errorf("%s: %s", Label(rec), Scrub(err.Error(), rec))
}
