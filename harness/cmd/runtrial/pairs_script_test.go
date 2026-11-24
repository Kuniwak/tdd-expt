package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The tests of scripts/pairs.sh run it on stand-ins for runtrial, classify,
// health, docker and python3; no trial runs. Every stand-in appends its
// command line and its environment to a log, so that the tests can check
// what another user of the host could read in the process table
// (DR-109, decision 2).

// pairsBin writes the stand-ins and returns the directory of runtrial,
// classify and health, the PATH with docker and python3 in front, and the
// directory of the logs of the processes. The fake runtrial looks up its group in the groups
// file, as runtrial does, and writes it to group.txt in its record, which
// the tests read and the real record does not have.
func pairsBin(t *testing.T) (bin, path, log string) {
	t.Helper()
	bin, stub, log := t.TempDir(), t.TempDir(), t.TempDir()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3")
	}
	// logged records a process in a file of its own:
	// "<name>\t<argument>\t<argument>...", then "env\t<name>\t<KEY=VALUE>"
	// lines.
	logged := func(name string) string {
		return `f=$(mktemp "` + log + `/proc.XXXXXX")
printf '%s' "` + name + `" >> "$f"
for a in "$@"; do printf '\t%s' "$a" >> "$f"; done
printf '\n' >> "$f"
env | while IFS= read -r kv; do printf 'env\t%s\t%s\n' "` + name + `" "$kv" >> "$f"; done
`
	}
	scripts := map[string]string{
		filepath.Join(bin, "runtrial"): "#!/bin/bash\n" + logged("runtrial") + `
rec= groups=
while [ $# -gt 0 ]; do
  case "$1" in -record) rec=$2 ;; -groups) groups=$2 ;; esac
  shift
done
mkdir -p "$rec"
awk -F'\t' -v n="$(basename "$rec")" '$1 == n { print $2 }' "$groups" > "$rec/group.txt"
echo '{"net":"tx-n","proxy":"tx-p","agent":"tx-a"}' > "$rec/containers.json"
echo '{}' > "$rec/summary.json"
`,
		filepath.Join(bin, "classify"): "#!/bin/bash\n" + logged("classify") + `
if grep -qx "$(cat "$1/group.txt")" "$FAKE_FAULTS" 2>/dev/null && [ ! -e "$1/../../attempt2" ]; then echo "harness fake fault"; else echo "none completed"; fi
`,
		filepath.Join(bin, "health"): "#!/bin/bash\n" + logged("health") + "echo OK\n",
		// hostversions -check passes, or fails as the host would differ
		// from the freeze record at $2 after FAKE_HOST_DIFFERS checks, or
		// as the record would be unreadable after FAKE_HOST_BROKEN checks;
		// FAKE_HOST_NOT_COMPARED makes it pass as before the record exists.
		filepath.Join(bin, "hostversions"): "#!/bin/bash\n" + `echo "$*" >> "` + log + `/hostversions"
n=$(wc -l < "` + log + `/hostversions" | tr -d ' ')
if [ -n "${FAKE_HOST_DIFFERS:-}" ] && [ "$n" -gt "$FAKE_HOST_DIFFERS" ]; then echo "host versions differ from $2: node java"; exit 1; fi
if [ -n "${FAKE_HOST_BROKEN:-}" ] && [ "$n" -gt "$FAKE_HOST_BROKEN" ]; then echo "hostversions: $2: no line"; exit 2; fi
if [ -n "${FAKE_HOST_NOT_COMPARED:-}" ]; then echo "host versions not compared: no $2"; fi
`,
		filepath.Join(stub, "docker"):  "#!/bin/bash\n" + logged("docker") + "case \"$1\" in events) exec sleep 600 ;; esac\nexit 0\n",
		filepath.Join(stub, "python3"): "#!/bin/bash\n" + logged("python3") + "exec " + python + " \"$@\"\n",
	}
	for p, s := range scripts {
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin, stub + ":" + os.Getenv("PATH"), log
}

// pairsCmd is scripts/pairs.sh with the arguments, run on the stand-ins of
// bin and the PATH path, with the environment env added. PAIRS_KEEP_PATH
// keeps the stand-in docker on the PATH ahead of Docker's.
func pairsCmd(bin, path string, args []string, env ...string) *exec.Cmd {
	cmd := exec.Command("bash", append([]string{"../../scripts/pairs.sh"}, args...)...)
	cmd.Env = append(append(os.Environ(), "PAIRS_BIN="+bin, "PATH="+path, "PAIRS_KEEP_PATH=1"), env...)
	return cmd
}

func runPairs(t *testing.T, runs, bin, path string, env ...string) {
	t.Helper()
	cmd := pairsCmd(bin, path, []string{"pilot", "1", "2", runs, "/dev/null"}, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pairs.sh: %v\n%s", err, out)
	}
}

// procs returns the logged command lines (name first) and environments.
func procs(t *testing.T, log string) (args [][]string, envs []string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(log, "proc.*"))
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, f := range files {
		all = append(all, lines(t, f)...)
	}
	for _, l := range all {
		f := strings.Split(l, "\t")
		if f[0] == "env" {
			envs = append(envs, strings.Join(f[1:], "\t"))
			continue
		}
		args = append(args, f)
	}
	return args, envs
}

var recordName = regexp.MustCompile(`^[0-9a-f]{12}$`)

func TestPairsScript_shouldKeepTheGroupsOffEveryCommandLineAndEnvironment(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	runs := filepath.Join(t.TempDir(), "pilot")

	// exercise
	runPairs(t, runs, bin, path)

	// verify: no argument and no environment value is a group label or
	// -group, and no path below the runs directory has a group label as an
	// element (the temporary directory of macOS has a T of its own)
	args, envs := procs(t, log)
	names := map[string]int{}
	for _, a := range args {
		names[a[0]]++
		for _, v := range a[1:] {
			if v == "T" || v == "C" || v == "-group" {
				t.Errorf("%s has %q on its command line: %q", a[0], v, a)
			}
			if rel, ok := strings.CutPrefix(v, runs); ok {
				for _, e := range strings.Split(rel, "/") {
					if e == "T" || e == "C" {
						t.Errorf("%s has a group in the path %q", a[0], v)
					}
				}
			}
		}
	}
	for _, e := range envs {
		_, kv, _ := strings.Cut(e, "\t")
		_, v, _ := strings.Cut(kv, "=")
		if v == "T" || v == "C" || strings.Contains(v, runs+"/") && regexp.MustCompile(`/[TC](/|$)`).MatchString(strings.TrimPrefix(v, runs)) {
			t.Errorf("a group in the environment: %q", e)
		}
	}
	if names["runtrial"] != 4 || names["classify"] != 4 || names["health"] != 2 || names["python3"] != 4 {
		t.Errorf("want 2 pairs of trials classified, checked and cleaned up, got %v", names)
	}
}

func TestPairsScript_shouldNameTheRecordsAtRandomAndMapThemToOneTrialOfEachGroup(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)
	runs := filepath.Join(t.TempDir(), "pilot")

	// exercise
	runPairs(t, runs, bin, path)

	// verify
	for _, pair := range []string{"pair1", "pair2"} {
		dir := filepath.Join(runs, pair, "attempt1")
		fi, err := os.Stat(filepath.Join(dir, "groups.tsv"))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("want groups.tsv readable by the owner only, got %v", fi.Mode().Perm())
		}
		var groups []string
		for _, l := range lines(t, filepath.Join(dir, "groups.tsv")) {
			name, g, _ := strings.Cut(l, "\t")
			if !recordName.MatchString(name) {
				t.Errorf("want a random record name, got %q", name)
			}
			got, err := os.ReadFile(filepath.Join(dir, name, "group.txt"))
			if err != nil || strings.TrimSpace(string(got)) != g {
				t.Errorf("want the trial of %s to run as %s, got %q, %v", name, g, got, err)
			}
			if _, err := os.Stat(filepath.Join(dir, name+".out")); err != nil {
				t.Error(err)
			}
			groups = append(groups, g)
		}
		sort.Strings(groups)
		if strings.Join(groups, ",") != "C,T" {
			t.Errorf("want one trial of each group, got %v", groups)
		}
		for _, g := range []string{"T", "C"} {
			if _, err := os.Stat(filepath.Join(dir, g)); err == nil {
				t.Errorf("want no record named %s", g)
			}
		}
	}
	if done := lines(t, filepath.Join(runs, "done.txt")); len(done) != 2 || !strings.HasSuffix(done[0], " attempt1") {
		t.Errorf("want both pairs accepted at attempt 1, got %v", done)
	}
}

func TestPairsScript_shouldRedoAPairWithAHarnessFaultAndLogNoGroup(t *testing.T) {
	// setup: the T trial of the first attempt has a harness-side fault
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)
	runs := filepath.Join(t.TempDir(), "pilot")
	faults := filepath.Join(t.TempDir(), "faults")
	if err := os.WriteFile(faults, []byte("T\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// exercise
	runPairs(t, runs, bin, path, "FAKE_FAULTS="+faults)

	// verify: redone at attempt 2 with new record names; the log does not
	// tell which group failed
	done := lines(t, filepath.Join(runs, "done.txt"))
	if len(done) != 2 || !strings.HasSuffix(done[0], " attempt2") || !strings.HasSuffix(done[1], " attempt2") {
		t.Errorf("want both pairs accepted at attempt 2, got %v", done)
	}
	first, second := lines(t, filepath.Join(runs, "pair1", "attempt1", "groups.tsv")), lines(t, filepath.Join(runs, "pair1", "attempt2", "groups.tsv"))
	if strings.Join(first, ",") == strings.Join(second, ",") {
		t.Error("want new record names for the attempt redone")
	}
	for _, l := range lines(t, filepath.Join(runs, "pairs.log")) {
		if strings.Contains(l, "T") && !strings.Contains(l, "Z ") {
			t.Errorf("the log names a group: %q", l)
		}
		if strings.Contains(l, "attempt 1") && !strings.Contains(l, "faults=[harness none ]") {
			t.Errorf("want the fault classes of attempt 1 sorted, got %q", l)
		}
	}
}

// layoutRuns makes a runs directory with an accepted pair of each layout:
// pair 1 with records T and C (before DR-109), pair 2 with random names.
func layoutRuns(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	writeFile(t, filepath.Join(runs, "done.txt"), "2 a attempt1\n1 b attempt2\n")
	writeFile(t, filepath.Join(runs, "pair2", "attempt1", "groups.tsv"), "0a1b2c3d4e5f\tT\nf0e1d2c3b4a5\tC\n")
	for _, rec := range []string{"pair1/attempt2/T", "pair1/attempt2/C", "pair2/attempt1/0a1b2c3d4e5f", "pair2/attempt1/f0e1d2c3b4a5"} {
		git := exec.Command("git", "init", "-q", "--bare", filepath.Join(runs, rec, "harness", "snap.git"))
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	return runs
}

func TestAcceptedScript_shouldListTheRecordsOfBothLayoutsWithoutGroups(t *testing.T) {
	skipUnlessScripts(t)
	runs := layoutRuns(t)
	out, err := exec.Command("bash", "../../scripts/accepted.sh", runs).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		runs + "/pair1/attempt2/T", runs + "/pair1/attempt2/C",
		runs + "/pair2/attempt1/0a1b2c3d4e5f", runs + "/pair2/attempt1/f0e1d2c3b4a5",
	}, "\n") + "\n"
	if string(out) != want {
		t.Errorf("want\n%s\ngot\n%s", want, out)
	}
}

func TestCheckSnapshotsScript_shouldCheckTheRecordsOfBothLayouts(t *testing.T) {
	// setup: the snapshot repository of one record of the new layout is
	// broken
	skipUnlessScripts(t)
	runs := layoutRuns(t)
	writeFile(t, filepath.Join(runs, "pair2", "attempt1", "f0e1d2c3b4a5", "harness", "snap.git", "HEAD"), "garbage")

	// exercise
	out, err := exec.Command("bash", "../../scripts/check-snapshots.sh", runs).Output()

	// verify
	if err != nil {
		t.Fatal(err)
	}
	if want := "pair 1 attempt2 ok\npair 2 attempt1 corrupt\n"; string(out) != want {
		t.Errorf("want\n%s\ngot\n%s", want, out)
	}
}

// homeDocker makes a HOME whose Docker directory has a docker that logs
// its calls to the file it returns.
func homeDocker(t *testing.T) (home, calls string) {
	t.Helper()
	home = t.TempDir()
	calls = filepath.Join(t.TempDir(), "home-docker")
	if err := os.MkdirAll(filepath.Join(home, ".docker", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/bash\necho \"$1\" >> \"" + calls + "\"\ncase \"$1\" in events) exec sleep 600 ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(home, ".docker", "bin", "docker"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, calls
}

func TestPairsScript_shouldUseTheTestsDockerOnThePath(t *testing.T) {
	// setup: Docker's directory under HOME has a docker of its own
	skipUnlessScripts(t)
	bin, path, log := pairsBin(t)
	home, calls := homeDocker(t)

	// execute
	runPairs(t, filepath.Join(t.TempDir(), "pilot"), bin, path, "HOME="+home)

	// assert: pairs.sh removed the containers with the stand-in
	args, _ := procs(t, log)
	rm := 0
	for _, a := range args {
		if a[0] == "docker" && len(a) > 1 && a[1] == "rm" {
			rm++
		}
	}
	if rm != 4 {
		t.Errorf("want the stand-in to remove the containers of 4 trials, got %d", rm)
	}
	if b, err := os.ReadFile(calls); err == nil {
		t.Errorf("want Docker's docker unused, got calls %q", b)
	}
}

func TestPairsScript_shouldPutDockersDirectoryFirstOnThePathByDefault(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path, _ := pairsBin(t)
	home, calls := homeDocker(t)
	cmd := exec.Command("bash", "../../scripts/pairs.sh", "pilot", "1", "1", filepath.Join(t.TempDir(), "pilot"), "/dev/null")
	cmd.Env = append(os.Environ(), "PAIRS_BIN="+bin, "PATH="+path, "HOME="+home)

	// execute
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pairs.sh: %v\n%s", err, out)
	}

	// assert
	if b, err := os.ReadFile(calls); err != nil || !strings.Contains(string(b), "rm") {
		t.Errorf("want Docker's docker to remove the containers, got %q, %v", b, err)
	}
}
