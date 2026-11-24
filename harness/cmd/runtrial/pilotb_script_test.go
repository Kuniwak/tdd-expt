package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// fakeBin writes stand-ins for runtrial, classify and health, and a docker
// stub on the PATH for the host monitor. The fake runtrial logs its
// arguments and writes a summary; classify reports a harness-side fault for
// the records listed in FAKE_FAULTS. With FAKE_CONTAINERS set, runtrial
// leaves a containers.json for the script to remove.
func fakeBin(t *testing.T) (bin, path string) {
	t.Helper()
	bin, stub := t.TempDir(), t.TempDir()
	scripts := map[string]string{
		filepath.Join(bin, "runtrial"): `#!/bin/sh
echo "$*" >> "$FAKE_LOG"
rec=
while [ $# -gt 0 ]; do [ "$1" = -record ] && rec=$2; shift; done
mkdir -p "$rec" && echo '{}' > "$rec/summary.json"
[ -n "${FAKE_CONTAINERS:-}" ] && echo '{"agent":"tx-a"}' > "$rec/containers.json"
exit 0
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

// skipUnlessScripts skips the tests that run the scripts (pairs.sh,
// pilot-b.sh, measure42.sh) and with them the host monitor on the host.
func skipUnlessScripts(t *testing.T) {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("runs the scripts and the host monitor on the host")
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
		if strings.Contains(c, "-group") {
			t.Errorf("want no group on the command line (DR-109; the pilot b runs as C), got %q", c)
		}
		for _, want := range []string{"-type a", "-phase pilot-b", "-first-stage 11", "-last-stage 20", "-start-dir /"} {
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

func TestPilotBScript_shouldStartFromTheThreeStartsOfThePilotBByDefault(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")
	cmd := exec.Command("bash", "../../scripts/pilot-b.sh", runs, "/dev/null", "11", "20", "1", "a")
	cmd.Env = append(os.Environ(), "PILOT_B_BIN="+bin, "PATH="+path, "FAKE_LOG="+filepath.Join(runs, "..", "calls.log"))

	// exercise
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pilot-b.sh: %v\n%s", err, out)
	}

	// verify: one trial from each of pilotb/start/{R,X,A}.
	calls := strings.Join(lines(t, filepath.Join(runs, "..", "calls.log")), "\n")
	for _, s := range []string{"R", "X", "A"} {
		if want := "-start-dir pilotb/start/" + s + " "; strings.Count(calls, want) != 1 {
			t.Errorf("want one trial with %q, got:\n%s", want, calls)
		}
	}
}

// TestPilotBStarts_shouldBeTheAuditSnapshotsWithAPackageAndATsconfig checks
// the starts of the pilot b (docs/pilot-b-plan.md 2, DR-104): the code of
// stage 10 of the audit, left as the fixture of the metrics, with a
// package.json and a tsconfig.json of TypeScript alone, at the version of
// the work image, and no test framework.
func TestPilotBStarts_shouldBeTheAuditSnapshotsWithAPackageAndATsconfig(t *testing.T) {
	dockerfile, err := os.ReadFile("../../env/image/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`ARG TYPESCRIPT_VERSION=(\S+)`).FindSubmatch(dockerfile)
	if m == nil {
		t.Fatal("no TYPESCRIPT_VERSION in the Dockerfile")
	}
	tsVersion := string(m[1])
	for _, s := range []string{"R", "X", "A"} {
		t.Run(s, func(t *testing.T) {
			start := filepath.Join("../../pilotb/start", s)
			var files []string
			if err := filepath.WalkDir(start, func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					rel, _ := filepath.Rel(start, p)
					files = append(files, filepath.ToSlash(rel))
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			sort.Strings(files)
			if got, want := strings.Join(files, ","), "package.json,src/index.ts,tsconfig.json"; got != want {
				t.Errorf("want files %s, got %s", want, got)
			}
			got, err := os.ReadFile(filepath.Join(start, "src", "index.ts"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("../../metrics/testdata/styles", s, "scoring/10-1/subject/src/index.ts"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Error("src/index.ts differs from the audit snapshot of stage 10")
			}
			var pkg struct {
				Type            string            `json:"type"`
				Scripts         map[string]string `json:"scripts"`
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			b, err := os.ReadFile(filepath.Join(start, "package.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &pkg); err != nil {
				t.Fatal(err)
			}
			if pkg.Type != "module" {
				t.Errorf("want an ES module package, got type %q", pkg.Type)
			}
			if len(pkg.Dependencies) != 0 || len(pkg.DevDependencies) != 1 || pkg.DevDependencies["typescript"] != tsVersion {
				t.Errorf("want TypeScript %s alone, got %v and %v", tsVersion, pkg.Dependencies, pkg.DevDependencies)
			}
			if _, ok := pkg.Scripts["test"]; ok {
				t.Errorf("want no test script, got %v", pkg.Scripts)
			}
			var tsconfig struct {
				CompilerOptions map[string]any `json:"compilerOptions"`
			}
			b, err = os.ReadFile(filepath.Join(start, "tsconfig.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &tsconfig); err != nil {
				t.Fatal(err)
			}
			if tsconfig.CompilerOptions["target"] != "ES2022" || tsconfig.CompilerOptions["module"] != "ESNext" {
				t.Errorf("want the target and module of the scoring (ES2022, ESNext), got %v", tsconfig.CompilerOptions)
			}
			if _, ok := tsconfig.CompilerOptions["types"]; ok {
				t.Errorf("want no types of a test framework, got %v", tsconfig.CompilerOptions["types"])
			}
		})
	}
}

func TestPilotBScript_shouldPassThePlanOfStagesOfTheRunsDirectory(t *testing.T) {
	// setup: a runs directory with a plan of stages, as for the run of a
	// cut plan with a real agent before the freeze (freeze-procedure.md 1)
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "cut-check")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(runs, "stage-plan.txt")
	if err := os.WriteFile(plan, []byte("# cut: typescript\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// exercise
	runPilotB(t, runs, bin, path)

	// verify
	calls := lines(t, filepath.Join(runs, "..", "calls.log"))
	if len(calls) != 4 {
		t.Fatalf("want 4 trials, got %d", len(calls))
	}
	for _, c := range calls {
		if !strings.Contains(c, "-stage-plan "+plan) {
			t.Errorf("want -stage-plan %s in %q", plan, c)
		}
	}
}

func TestPilotBScript_shouldRunEveryStageWithoutAPlanOfStages(t *testing.T) {
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")

	runPilotB(t, runs, bin, path)

	for _, c := range lines(t, filepath.Join(runs, "..", "calls.log")) {
		if strings.Contains(c, "-stage-plan") {
			t.Errorf("want no -stage-plan in %q", c)
		}
	}
}

func TestPilotBScript_shouldMergeStagesWhenAsked(t *testing.T) {
	// setup: the stronger subject of docs/pilot-b-plan.md 8.4
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b-merged")

	// exercise
	runPilotB(t, runs, bin, path, "PILOT_B_MERGE=1")

	// verify
	for _, c := range lines(t, filepath.Join(runs, "..", "calls.log")) {
		if !strings.Contains(c, " -merge") {
			t.Errorf("want -merge in %q", c)
		}
	}
}

func TestPilotBScript_shouldNotMergeStagesByDefault(t *testing.T) {
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")

	runPilotB(t, runs, bin, path)

	for _, c := range lines(t, filepath.Join(runs, "..", "calls.log")) {
		if strings.Contains(c, "-merge") {
			t.Errorf("want no -merge in %q", c)
		}
	}
}

func TestPilotBScript_shouldRecordATrialStoppedInItsFourthAttemptAsMissing(t *testing.T) {
	// setup: repetition 1 of R stopped in its fourth attempt
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	runs := filepath.Join(t.TempDir(), "pilot-b")
	for _, a := range []string{"attempt1", "attempt2", "attempt3", "attempt4"} {
		if err := os.MkdirAll(filepath.Join(runs, "rep1", "R", a), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// exercise
	runPilotB(t, runs, bin, path)

	// verify: the other 3 trials run; repetition 1 of R is missing without
	// a fifth attempt
	if calls := lines(t, filepath.Join(runs, "..", "calls.log")); len(calls) != 3 {
		t.Errorf("want 3 trials, got %d: %v", len(calls), calls)
	}
	if _, err := os.Stat(filepath.Join(runs, "rep1", "R", "attempt5")); err == nil {
		t.Error("want no fifth attempt")
	}
	if missing := lines(t, filepath.Join(runs, "missing.txt")); len(missing) != 1 || missing[0] != "1 R" {
		t.Errorf("want repetition 1 of R missing, got %q", missing)
	}
}

// loggingDocker returns a PATH with a docker in front that logs its first
// argument to the file it returns.
func loggingDocker(t *testing.T, path string) (string, string) {
	t.Helper()
	dir, calls := t.TempDir(), filepath.Join(t.TempDir(), "docker")
	stub := "#!/bin/sh\necho \"$1\" >> \"" + calls + "\"\ncase \"$1\" in events) exec sleep 600 ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir + ":" + path, calls
}

func TestPilotBScript_shouldUseTheTestsDockerOnThePathWithPairsKeepPath(t *testing.T) {
	// setup: Docker's directory under HOME has a docker of its own
	skipUnlessScripts(t)
	bin, path := fakeBin(t)
	path, calls := loggingDocker(t, path)
	home, homeCalls := homeDocker(t)

	// exercise
	runPilotB(t, filepath.Join(t.TempDir(), "pilot-b"), bin, path, "HOME="+home, "PAIRS_KEEP_PATH=1", "FAKE_CONTAINERS=1")

	// verify: the docker on the PATH removed the containers of the 4 trials
	rm := 0
	for _, c := range lines(t, calls) {
		if c == "rm" {
			rm++
		}
	}
	if rm != 4 {
		t.Errorf("want the stand-in to remove the containers of 4 trials, got %d", rm)
	}
	if b, err := os.ReadFile(homeCalls); err == nil {
		t.Errorf("want Docker's docker unused, got calls %q", b)
	}
}
