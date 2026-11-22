package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fakeBin writes stand-ins for runtrial, classify and health, and a docker
// stub on the PATH for the host monitor. The fake runtrial logs its
// arguments and writes a summary; classify reports a harness-side fault for
// the records listed in FAKE_FAULTS.
func fakeBin(t *testing.T) (bin, path string) {
	t.Helper()
	bin, stub := t.TempDir(), t.TempDir()
	scripts := map[string]string{
		filepath.Join(bin, "runtrial"): `#!/bin/sh
echo "$*" >> "$FAKE_LOG"
rec=
while [ $# -gt 0 ]; do [ "$1" = -record ] && rec=$2; shift; done
mkdir -p "$rec" && echo '{}' > "$rec/summary.json"
`,
		filepath.Join(bin, "classify"): `#!/bin/sh
if grep -qx "$1" "$FAKE_FAULTS" 2>/dev/null; then echo "harness fake fault"; else echo "none completed"; fi
`,
		filepath.Join(bin, "health"): "#!/bin/sh\necho OK\n",
		filepath.Join(stub, "docker"): "#!/bin/sh\ncase \"$1\" in events) exec sleep 600 ;; esac\nexit 0\n",
	}
	for p, s := range scripts {
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin, stub + ":" + os.Getenv("PATH")
}

func runPilotB(t *testing.T, runs, bin, path string, env ...string) {
	t.Helper()
	r, x := startDir(t), startDir(t)
	cmd := exec.Command("bash", "../../scripts/pilot-b.sh", runs, "/dev/null", "11", "20", "2", "a", "R="+r, "X="+x)
	cmd.Env = append(append(os.Environ(), "PILOT_B_BIN="+bin, "PATH="+path, "FAKE_LOG="+filepath.Join(runs, "..", "calls.log")), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pilot-b.sh: %v\n%s", err, out)
	}
}

func skipUnlessScripts(t *testing.T) {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("runs scripts/pilot-b.sh and the host monitor on the host")
	}
}

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestPilotBScript_shouldRunEveryStartEveryRepetitionOnce(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")

	// exercise
	runPilotB(t, runs, bin, path)

	// verify: 2 starts x 2 repetitions, each from stage 11 to 20 in the C
	// condition, the starts of a repetition on the same pair (the same
	// samples), and each accepted at its first attempt.
	calls := lines(t, filepath.Join(runs, "..", "calls.log"))
	if len(calls) != 4 {
		t.Fatalf("want 4 trials, got %d: %v", len(calls), calls)
	}
	for _, c := range calls {
		for _, want := range []string{"-group C", "-type a", "-phase pilot-b", "-first-stage 11", "-last-stage 20", "-start-dir /"} {
			if !strings.Contains(c, want) {
				t.Errorf("want %q in %q", want, c)
			}
		}
	}
	done := lines(t, filepath.Join(runs, "done.txt"))
	sort.Strings(done)
	want := []string{"1 R attempt1", "1 X attempt1", "2 R attempt1", "2 X attempt1"}
	if strings.Join(done, ",") != strings.Join(want, ",") {
		t.Errorf("want done %v, got %v", want, done)
	}
	for _, rep := range []string{"1", "2"} {
		for _, s := range []string{"R", "X"} {
			if _, err := os.Stat(filepath.Join(runs, "rep"+rep, s, "attempt1", "summary.json")); err != nil {
				t.Error(err)
			}
		}
	}
	pairs := map[string]bool{}
	for _, c := range calls {
		f := strings.Fields(c)
		for i := range f {
			if f[i] == "-pair" {
				pairs[f[i+1]] = true
			}
		}
	}
	if len(pairs) != 2 || !pairs["3001"] || !pairs["3002"] {
		t.Errorf("want pairs 3001 and 3002, got %v", pairs)
	}
	if order := lines(t, filepath.Join(runs, "order.txt")); len(order) != 4 {
		t.Errorf("want the order of 4 trials kept, got %v", order)
	}
}

func TestPilotBScript_shouldRedoATrialWithAHarnessFaultAndSkipDoneTrialsOnARestart(t *testing.T) {
	// setup: the first attempt of repetition 1 of R has a harness-side fault.
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")
	faults := filepath.Join(t.TempDir(), "faults")
	if err := os.WriteFile(faults, []byte(filepath.Join(runs, "rep1", "R", "attempt1")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// exercise: run, then start again.
	runPilotB(t, runs, bin, path, "FAKE_FAULTS="+faults)
	runPilotB(t, runs, bin, path, "FAKE_FAULTS="+faults)

	// verify: 5 trials in all (one redone, none run again on the restart).
	if calls := lines(t, filepath.Join(runs, "..", "calls.log")); len(calls) != 5 {
		t.Errorf("want 5 trials, got %d", len(calls))
	}
	done := strings.Join(lines(t, filepath.Join(runs, "done.txt")), ",")
	if !strings.Contains(done, "1 R attempt2") || strings.Count(done, "attempt") != 4 {
		t.Errorf("want repetition 1 of R accepted at attempt 2 and 4 trials done, got %s", done)
	}
}
