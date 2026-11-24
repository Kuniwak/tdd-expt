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

func TestPairsScript_shouldCheckTheHostVersionsAgainstTheFreezeRecordBeforeEachAttempt(t *testing.T) {
	// setup
	bin, path, log := pairsBin(t)
	freeze := filepath.Join(t.TempDir(), "freeze.md")

	// execute
	runPairs(t, t.TempDir(), bin, path, "PAIRS_FREEZE="+freeze)

	// assert: one check before each of the two pairs
	if got := lines(t, filepath.Join(log, "hostversions")); len(got) != 2 || got[0] != "-check "+freeze {
		t.Errorf("want two checks against %s, got %q", freeze, got)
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
