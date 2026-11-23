package layout_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/layout"
)

// attempt makes an attempt directory with the given groups.tsv ("" for none,
// the old layout with T and C).
func attempt(t *testing.T, groups string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pair1", "attempt1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if groups != "" {
		if err := os.WriteFile(filepath.Join(dir, layout.GroupsFile), []byte(groups), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGroups_shouldReadTAndCOfTheOldLayout(t *testing.T) {
	dir := attempt(t, "")
	got, err := layout.Groups(dir)
	want := []layout.Trial{{"T", filepath.Join(dir, "T")}, {"C", filepath.Join(dir, "C")}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v, %v", want, got, err)
	}
}

func TestGroups_shouldReadTheRecordNamesOfTheGroupsFileTFirst(t *testing.T) {
	dir := attempt(t, "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n")
	got, err := layout.Groups(dir)
	want := []layout.Trial{{"T", filepath.Join(dir, "f0e1d2c3b4a5")}, {"C", filepath.Join(dir, "0a1b2c3d4e5f")}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v, %v", want, got, err)
	}
}

func TestRecords_shouldListTheRecordsSortedByNameWithoutTheGroups(t *testing.T) {
	dir := attempt(t, "f0e1d2c3b4a5\tT\n0a1b2c3d4e5f\tC\n")
	got, err := layout.Records(dir)
	want := []string{filepath.Join(dir, "0a1b2c3d4e5f"), filepath.Join(dir, "f0e1d2c3b4a5")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v, %v", want, got, err)
	}
}

func TestRecords_shouldListTAndCOfTheOldLayout(t *testing.T) {
	dir := attempt(t, "")
	got, err := layout.Records(dir)
	want := []string{filepath.Join(dir, "T"), filepath.Join(dir, "C")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v, %v", want, got, err)
	}
}

func TestGroups_shouldRejectAGroupsFileWithoutOneTrialOfEachGroup(t *testing.T) {
	for name, groups := range map[string]string{
		"two T":     "0a1b2c3d4e5f\tT\nf0e1d2c3b4a5\tT\n",
		"one trial": "0a1b2c3d4e5f\tC\n",
		"three":     "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n0a0a0a0a0a0a\tC\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := layout.Groups(attempt(t, groups)); err == nil {
				t.Error("want an error")
			}
			if _, err := layout.Records(attempt(t, groups)); err == nil {
				t.Error("want an error from Records too")
			}
		})
	}
}

func TestParseGroups_shouldRejectMalformedLinesWithoutPrintingThem(t *testing.T) {
	for name, groups := range map[string]string{
		"bad group":     "0a1b2c3d4e5f\tX\n",
		"one field":     "0a1b2c3d4e5f\n",
		"three fields":  "0a1b2c3d4e5f\tT\tx\n",
		"path":          "a/b\tT\n",
		"dot":           ".\tT\n",
		"dot dot":       "..\tT\n",
		"empty name":    "\tT\n",
		"repeated name": "0a1b2c3d4e5f\tT\n0a1b2c3d4e5f\tC\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := layout.ParseGroups(strings.NewReader(groups))
			if err == nil {
				t.Fatal("want an error")
			}
			if strings.Contains(err.Error(), "\t") || strings.Contains(err.Error(), "0a1b2c3d4e5f") {
				t.Errorf("want the line left out of the error, got %q", err)
			}
		})
	}
}

func TestParseGroups_shouldSkipEmptyLines(t *testing.T) {
	got, err := layout.ParseGroups(strings.NewReader("a\tT\n\nb\tC\n"))
	if err != nil || !reflect.DeepEqual(got, map[string]string{"a": "T", "b": "C"}) {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestGroupOf_shouldLookUpTheBaseNameOfTheRecord(t *testing.T) {
	dir := attempt(t, "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n")
	file := filepath.Join(dir, layout.GroupsFile)
	for rec, want := range map[string]string{filepath.Join(dir, "f0e1d2c3b4a5"): "T", filepath.Join(dir, "0a1b2c3d4e5f") + "/": "C"} {
		if got, err := layout.GroupOf(file, rec); err != nil || got != want {
			t.Errorf("%s: want %s, got %q, %v", rec, want, got, err)
		}
	}
	if _, err := layout.GroupOf(file, filepath.Join(dir, "000000000000")); err == nil {
		t.Error("want an error for a record not in the file")
	}
	if _, err := layout.GroupOf(filepath.Join(dir, "none.tsv"), filepath.Join(dir, "f0e1d2c3b4a5")); err == nil {
		t.Error("want an error for a missing file")
	}
}

func TestParseGroups_shouldNameTheLineOfAnError(t *testing.T) {
	_, err := layout.ParseGroups(strings.NewReader("a\tT\nb\tX\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2 ") {
		t.Errorf("want an error naming line 2, got %v", err)
	}
}
