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

// pairsLog is a pairs.log of five pairs: pair 1 accepted at attempt 1
// after which the host's versions differed; pair 2 redone after an attempt
// after which they differed, and accepted at attempt 2 without a
// difference; pair 3 accepted without one; pair 4 missing after a
// difference at its last attempt; pair 5 accepted at attempt 2 after which
// they differed.
const pairsLog = `2026-12-01T00:00:00Z pair 1 attempt 1: host versions differ after the attempt: node
2026-12-01T00:00:01Z pair 1 attempt 1: faults=[none none ] health=ok
2026-12-01T00:00:02Z pair 2 attempt 1: host versions differ after the attempt: java ruby
2026-12-01T00:00:03Z pair 2 attempt 1: faults=[harness none ] health=ok
2026-12-01T00:00:04Z pair 2 attempt 2: faults=[none none ] health=ok
2026-12-01T00:00:05Z pair 3 attempt 1: faults=[none none ] health=ok
2026-12-01T00:00:06Z pair 4 attempt 4: host versions differ after the attempt: node
2026-12-01T00:00:07Z pair 4: harness-side faults in 4 attempts; recorded as missing
2026-12-01T00:00:08Z pair 5 attempt 2: host versions differ after the attempt: node
2026-12-01T00:00:09Z pair 5 attempt 2: faults=[none none ] health=ok
`

const doneTxt = "1 a attempt1\n2 b attempt2\n3 a attempt1\n5 c attempt2\n"

func TestCountChanged_shouldCountTheAcceptedPairsWhoseAttemptHadTheHostChange(t *testing.T) {
	// execute
	got, err := hostver.CountChanged(strings.NewReader(pairsLog), strings.NewReader(doneTxt))

	// assert: pairs 1 and 5 of the 4 accepted; 4 attempts with the line
	want := hostver.Changed{Accepted: 4, Changed: 2, Attempts: 4}
	if err != nil || got != want {
		t.Errorf("want %+v, got %+v, %v", want, got, err)
	}
}

func TestCountChanged_shouldCountNothingWithoutTheLine(t *testing.T) {
	// setup
	log := "2026-12-01T00:00:00Z pair 1: host versions not compared: no ../docs/freeze.md before the fixing before the pilot b (G137)\n" +
		"2026-12-01T00:00:01Z pair 1 attempt 1: faults=[none none ] health=ok\n"

	// execute
	got, err := hostver.CountChanged(strings.NewReader(log), strings.NewReader("1 a attempt1\n"))

	// assert
	if want := (hostver.Changed{Accepted: 1}); err != nil || got != want {
		t.Errorf("want %+v, got %+v, %v", want, got, err)
	}
}

func TestCountChanged_shouldFailOnAMalformedDoneTxt(t *testing.T) {
	// execute
	_, err := hostver.CountChanged(strings.NewReader(pairsLog), strings.NewReader("1 a\n"))

	// assert
	if err == nil {
		t.Error("want an error")
	}
}
