package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runPairsFailing runs pairs.sh in the pilot for pairs 1 and 2 and returns
// its output and error.
func runPairsFailing(t *testing.T, runs, bin, path string, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "../../scripts/pairs.sh", "pilot", "1", "2", runs, "/dev/null")
	cmd.Env = append(append(os.Environ(), "PAIRS_BIN="+bin, "PATH="+path), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPairsScript_shouldCheckTheHostVersionsAgainstTheFreezeRecordBeforeAndAfterEachAttempt(t *testing.T) {
	// setup
	bin, path, log := pairsBin(t)
	freeze := filepath.Join(t.TempDir(), "freeze.md")

	// execute
	runPairs(t, t.TempDir(), bin, path, "PAIRS_FREEZE="+freeze)

	// assert: one check before and one after the attempt of each of the two
	// pairs
	got := lines(t, filepath.Join(log, "hostversions"))
	if len(got) != 4 {
		t.Errorf("want four checks, got %q", got)
	}
	for _, l := range got {
		if l != "-check "+freeze {
			t.Errorf("want checks against %s, got %q", freeze, l)
		}
	}
}

// runOnePair runs pairs.sh in the pilot for pair 1 only and returns its
// runs directory and pairs.log.
func runOnePair(t *testing.T, bin, path string, env ...string) (string, string) {
	t.Helper()
	runs := t.TempDir()
	cmd := exec.Command("bash", "../../scripts/pairs.sh", "pilot", "1", "1", runs, "/dev/null")
	cmd.Env = append(append(os.Environ(), "PAIRS_BIN="+bin, "PATH="+path), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pairs.sh: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(runs, "pairs.log"))
	if err != nil {
		t.Fatal(err)
	}
	return runs, string(b)
}

func TestPairsScript_shouldLogAHostChangeDuringTheAttemptAndKeepThePair(t *testing.T) {
	// setup: the host differs from the freeze record after the attempt
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)

	// execute
	runs, log := runOnePair(t, bin, path, "FAKE_HOST_DIFFERS=1")

	// assert: the line names the tools, not the groups, before the faults
	// line; the pair is accepted at attempt 1 (ITT)
	ls := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	if len(ls) != 2 || !strings.HasSuffix(ls[0], " pair 1 attempt 1: host versions differ after the attempt: node java") ||
		!strings.Contains(ls[1], "pair 1 attempt 1: faults=") {
		t.Errorf("want the line of the change before the faults line, got %q", ls)
	}
	if done := lines(t, filepath.Join(runs, "done.txt")); len(done) != 1 || done[0] != "1 "+strings.Fields(lines(t, filepath.Join(runs, "types.txt"))[0])[1]+" attempt1" {
		t.Errorf("want pair 1 accepted at attempt 1, got %q", done)
	}
	if _, err := os.Stat(filepath.Join(runs, "pair1", "attempt2")); err == nil {
		t.Error("want no second attempt")
	}
}

func TestPairsScript_shouldLogAFailedCheckAfterTheAttemptAndKeepThePair(t *testing.T) {
	// setup: the freeze record cannot be read after the attempt
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)

	// execute
	runs, log := runOnePair(t, bin, path, "FAKE_HOST_BROKEN=1")

	// assert
	if !strings.Contains(log, "pair 1 attempt 1: host versions not compared after the attempt: hostversions: ") {
		t.Errorf("want the failed check in the log, got %q", log)
	}
	if done := lines(t, filepath.Join(runs, "done.txt")); len(done) != 1 {
		t.Errorf("want pair 1 accepted, got %q", done)
	}
}

func TestPairsScript_shouldNotLogTheCheckAfterTheAttemptBeforeTheRecordExists(t *testing.T) {
	// setup: no freeze record yet (G137)
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)

	// execute
	_, log := runOnePair(t, bin, path, "FAKE_HOST_NOT_COMPARED=1")

	// assert: the note before the attempt only
	if n := strings.Count(log, "not compared"); n != 1 || !strings.Contains(log, "pair 1: host versions not compared") {
		t.Errorf("want one note before the attempt, got %q", log)
	}
}

func TestPairsScript_shouldCheckTheFreezeRecordOfTheRepositoryByDefault(t *testing.T) {
	// setup
	bin, path, log := pairsBin(t)

	// execute
	runPairs(t, t.TempDir(), bin, path)

	// assert
	got := lines(t, filepath.Join(log, "hostversions"))
	if len(got) == 0 || got[0] != "-check ../docs/freeze.md" {
		t.Errorf("want checks against ../docs/freeze.md, got %q", got)
	}
}

func TestPairsScript_shouldStopWithoutStartingAPairWhenTheHostVersionsDiffer(t *testing.T) {
	// setup: the host changes after pair 1
	bin, path, log := pairsBin(t)
	runs := t.TempDir()

	// execute
	out, err := runPairsFailing(t, runs, bin, path, "FAKE_HOST_DIFFERS=1")

	// assert: pair 1 ran; pair 2 has no attempt and is neither accepted nor
	// missing, and the script stops as on a harness-side fault
	if err == nil {
		t.Error("want pairs.sh to fail")
	}
	if n := len(runtrialPlans(t, log)); n != 2 {
		t.Errorf("want the 2 trials of pair 1 only, got %d", n)
	}
	if _, err := os.Stat(filepath.Join(runs, "pair2", "attempt1")); err == nil {
		t.Error("want no attempt of pair 2")
	}
	missing, _ := os.ReadFile(filepath.Join(runs, "missing.txt"))
	done, _ := os.ReadFile(filepath.Join(runs, "done.txt"))
	if len(missing) != 0 || strings.Contains(string(done), "2 ") {
		t.Errorf("want pair 2 neither missing nor accepted, got %q and %q", missing, done)
	}
	if !strings.Contains(out, "pair 2: not started: host versions differ") {
		t.Errorf("want the log to say why, got %s", out)
	}
}
