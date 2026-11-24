package hostver_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/hostver"
)

var frozen = map[string]string{"java": "openjdk version \"21.0.2\"\nOpenJDK Runtime", "node": "v22.11.0", "ruby": "ruby 3.3.6"}

// freeze writes a freeze record with the line of the versions in a code
// block, as freeze-procedure.md has it.
func freeze(t *testing.T, v map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "freeze.md")
	body := "# Freeze\n\n```\n" + hostver.Line(v) + "\n```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLine_shouldBeOneLineThatTheRecordIsReadBack(t *testing.T) {
	// execute
	line := hostver.Line(frozen)

	// assert
	if strings.Contains(line, "\n") || !strings.HasPrefix(line, "host-versions: ") {
		t.Errorf("want one line starting with host-versions:, got %q", line)
	}
}

func TestCompare_shouldFindTheSameVersions(t *testing.T) {
	// execute
	c, err := hostver.Compare(freeze(t, frozen), frozen)

	// assert
	if err != nil || !c.Compared || len(c.Differ) != 0 {
		t.Errorf("want compared and the same, got %+v, %v", c, err)
	}
}

func TestCompare_shouldNameTheToolsThatDiffer(t *testing.T) {
	// setup: Ruby updated, Node missing
	got := map[string]string{"java": frozen["java"], "ruby": "ruby 3.4.0"}

	// execute
	c, err := hostver.Compare(freeze(t, frozen), got)

	// assert
	if err != nil || !c.Compared || !slices.Equal(c.Differ, []string{"node", "ruby"}) {
		t.Errorf("want node and ruby to differ, got %+v, %v", c, err)
	}
}

func TestCompare_shouldNameAToolTheRecordDoesNotHave(t *testing.T) {
	// setup
	got := map[string]string{"java": frozen["java"], "node": frozen["node"], "ruby": frozen["ruby"], "python": "3.13"}

	// execute
	c, err := hostver.Compare(freeze(t, frozen), got)

	// assert
	if err != nil || !slices.Equal(c.Differ, []string{"python"}) {
		t.Errorf("want python to differ, got %+v, %v", c, err)
	}
}

func TestCompare_shouldCompareNothingBeforeTheFreeze(t *testing.T) {
	// execute: no freeze.md yet (G137)
	c, err := hostver.Compare(filepath.Join(t.TempDir(), "freeze.md"), frozen)

	// assert
	if err != nil || c.Compared {
		t.Errorf("want nothing compared, got %+v, %v", c, err)
	}
}

func TestCompare_shouldFailOnAFreezeRecordWithoutTheVersions(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), "freeze.md")
	if err := os.WriteFile(path, []byte("# Freeze\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := hostver.Compare(path, frozen)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestFrozen_shouldFailOnARecordWithTwoLinesOfTheVersions(t *testing.T) {
	// setup: the line of pre-pilot-b and a second one written at the freeze
	path := filepath.Join(t.TempDir(), "freeze.md")
	body := "```\n" + hostver.Line(frozen) + "\n```\n\n```\n" + hostver.Line(frozen) + "\n```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := hostver.Frozen(path)

	// assert
	if err == nil {
		t.Error("want an error for two lines of the versions")
	}
}

func TestCompare_shouldFailOnAMalformedLine(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), "freeze.md")
	if err := os.WriteFile(path, []byte("host-versions: {\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := hostver.Compare(path, frozen)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestCompare_shouldFailOnAnUnreadableRecord(t *testing.T) {
	// execute: a directory in place of the file
	_, err := hostver.Compare(t.TempDir(), frozen)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

// record writes a trial record pair<p>/attempt1/<name> with its
// host-versions.json, or none when v is nil.
func record(t *testing.T, runs, p, name string, v map[string]string) string {
	t.Helper()
	dir := filepath.Join(runs, "pair"+p, "attempt1", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if v != nil {
		b := []byte(strings.TrimPrefix(hostver.Line(v), "host-versions: "))
		if err := os.WriteFile(filepath.Join(dir, "host-versions.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCountRecords_shouldCountTheRecordsAndPairsThatDiffer(t *testing.T) {
	// setup: pair 1 the same, pair 2 one record with Ruby updated, pair 3
	// both updated, pair 4 a record without the file
	runs := t.TempDir()
	newer := map[string]string{"java": frozen["java"], "node": frozen["node"], "ruby": "ruby 3.4.0"}
	dirs := []string{
		record(t, runs, "1", "a", frozen), record(t, runs, "1", "b", frozen),
		record(t, runs, "2", "a", frozen), record(t, runs, "2", "b", newer),
		record(t, runs, "3", "a", newer), record(t, runs, "3", "b", newer),
		record(t, runs, "4", "a", frozen), record(t, runs, "4", "b", nil),
	}

	// execute
	got := hostver.CountRecords(frozen, dirs)

	// assert
	want := hostver.Count{Records: 8, Differ: 3, Unreadable: 1, Pairs: 3}
	if got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

func TestCountRecords_shouldCountAMalformedFileAsUnreadable(t *testing.T) {
	// setup
	runs := t.TempDir()
	dir := record(t, runs, "1", "a", nil)
	if err := os.WriteFile(filepath.Join(dir, "host-versions.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got := hostver.CountRecords(frozen, []string{dir})

	// assert
	if want := (hostver.Count{Records: 1, Unreadable: 1, Pairs: 1}); got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
}
