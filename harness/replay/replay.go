// Package replay re-runs the subject's tests at every snapshot of a trial
// after the trial, with reporters attached through the frameworks' official
// extension points, so that test cases and their results are observed rather
// than inferred (DR-090). Nothing is instrumented during the trial.
package replay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// Framework is a supported test framework (DR-091).
type Framework string

const (
	NodeTest    Framework = "node:test"
	Vitest      Framework = "vitest"
	Unsupported Framework = "unsupported"
	// NoTests means the snapshot has no test script.
	NoTests Framework = "none"
)

// Observation is what the replay saw at one snapshot.
type Observation struct {
	Commit    string
	Tool      string // the tool call id the snapshot follows
	Framework Framework
	// Tests maps each test case (file and name) to whether it passed.
	Tests map[string]bool
	// Consistent is false when two runs disagreed or a run timed out;
	// such a snapshot is not judged.
	Consistent bool
	// TestFiles are the files the framework reported tests in.
	TestFiles []string
	// Changed are the paths the snapshot changed.
	Changed []string
}

// Green reports whether every test passed in a judged snapshot with tests.
func (o Observation) Green() bool {
	if !o.Consistent || len(o.Tests) == 0 {
		return false
	}
	for _, ok := range o.Tests {
		if !ok {
			return false
		}
	}
	return true
}

// npmPlaceholder is the test script npm init writes; it means no tests yet.
const npmPlaceholder = `echo "Error: no test specified" && exit 1`

// Detect returns the framework of a test script.
func Detect(script string) Framework {
	switch {
	case strings.TrimSpace(script) == "", strings.TrimSpace(script) == npmPlaceholder:
		return NoTests
	case strings.Contains(script, "vitest"):
		return Vitest
	case strings.Contains(script, "node") && strings.Contains(script, "--test"):
		return NodeTest
	}
	return Unsupported
}

// Runner re-runs tests inside a container of the harness environment.
type Runner struct {
	Trial        *env.Trial
	ReportersDir string // host directory with node-reporter.mjs and vitest-reporter.mjs
	Timeout      time.Duration
}

const (
	// TreeDir is where Load puts the tree in the container.
	TreeDir     = "/home/dev/replay"
	reporterDir = "/home/dev/replay-reporters"
	cacheDir    = "/home/dev/replay-cache"
	outFile     = "/home/dev/replay-events.jsonl"
)

// Prepare copies the reporters into the container.
func (r Runner) Prepare() error {
	if _, err := r.Trial.Docker("exec", r.Trial.Agent, "mkdir", "-p", reporterDir, cacheDir); err != nil {
		return err
	}
	for _, f := range []string{"node-reporter.mjs", "vitest-reporter.mjs"} {
		if _, err := r.Trial.Docker("cp", filepath.Join(r.ReportersDir, f), r.Trial.Agent+":"+reporterDir+"/"+f); err != nil {
			return err
		}
	}
	return nil
}

// Observe re-runs the tests of one snapshot exported to the host directory
// tree, twice, and reports what it saw.
func (r Runner) Observe(tree string) (Observation, error) {
	o := Observation{Tests: map[string]bool{}, Consistent: true}
	script := ""
	if b, err := os.ReadFile(filepath.Join(tree, "package.json")); err == nil {
		var pj struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(b, &pj) == nil {
			script = pj.Scripts["test"]
		}
	}
	o.Framework = Detect(script)
	if o.Framework == NoTests || o.Framework == Unsupported {
		return o, nil
	}
	if err := r.Load(tree); err != nil {
		return o, err
	}
	first, ok1 := r.Run(o.Framework, "", nil)
	second, ok2 := r.Run(o.Framework, "", nil)
	if !ok1 || !ok2 || !sameResults(first, second) {
		o.Consistent = false
	}
	files := map[string]bool{}
	for _, e := range first {
		file := strings.TrimPrefix(e.File, TreeDir+"/")
		o.Tests[file+"\x00"+e.Name] = e.Passed
		files[file] = true
	}
	for f := range files {
		o.TestFiles = append(o.TestFiles, f)
	}
	return o, nil
}

// Load copies the tree into the container and restores node_modules from the
// lockfile, once per lockfile.
func (r Runner) Load(tree string) error {
	d, a := r.Trial.Docker, r.Trial.Agent
	if _, err := d("exec", a, "rm", "-rf", TreeDir); err != nil {
		return err
	}
	// Stream the tree as tar into the container as the agent's user, so the
	// files are writable (docker cp would make them root's, and the
	// container's root has no capabilities to change that).
	if err := copyIn(a, tree, TreeDir); err != nil {
		return err
	}
	restore := `cd ` + TreeDir + ` && if [ -f package-lock.json ]; then h=$(sha256sum package-lock.json | cut -c1-16); ` +
		`if [ ! -d ` + cacheDir + `/$h/node_modules ]; then npm ci --ignore-scripts --no-audit --no-fund >/dev/null 2>&1 && mkdir -p ` + cacheDir + `/$h && mv node_modules ` + cacheDir + `/$h/; fi; ` +
		`ln -sfn ` + cacheDir + `/$h/node_modules node_modules; fi`
	_, err := d("exec", a, "sh", "-c", restore)
	return err
}

// Event is one test case's result as a reporter wrote it.
type Event struct {
	File   string `json:"file"`
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}

// Run runs the test script of the loaded tree once with the framework's
// reporter and returns the events, or ok false when the run timed out.
// CI=true keeps a bare "vitest" script from starting watch mode. A non-empty
// filter is a regular expression that selects test cases by name; env adds
// environment variables.
func (r Runner) Run(f Framework, filter string, env []string) ([]Event, bool) {
	d, a := r.Trial.Docker, r.Trial.Agent
	_, _ = d("exec", a, "rm", "-f", outFile)
	secs := fmt.Sprint(int(r.Timeout.Seconds()))
	args := []string{"exec", "-w", TreeDir, "-e", "CI=true"}
	for _, kv := range env {
		args = append(args, "-e", kv)
	}
	switch f {
	case NodeTest:
		opts := "--test-reporter=" + reporterDir + "/node-reporter.mjs --test-reporter-destination=" + outFile
		if filter != "" {
			opts += ` "--test-name-pattern=` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(filter) + `"`
		}
		args = append(args, "-e", "NODE_OPTIONS="+opts, a, "timeout", secs, "npm", "test")
	case Vitest:
		args = append(args, "-e", "REPLAY_OUT="+outFile, a, "timeout", secs, "npm", "test", "--", "--reporter="+reporterDir+"/vitest-reporter.mjs")
		if filter != "" {
			args = append(args, "-t", filter)
		}
	}
	start := time.Now()
	_, _ = d(args...)
	if time.Since(start) >= r.Timeout {
		return nil, false
	}
	out, err := d("exec", a, "cat", outFile)
	if err != nil {
		return nil, true // no events: no test cases ran
	}
	var events []Event
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var e Event
		if json.Unmarshal([]byte(line), &e) == nil && e.Name != "" {
			events = append(events, e)
		}
	}
	return events, true
}

func sameResults(a, b []Event) bool {
	m := map[string]bool{}
	for _, e := range a {
		m[e.File+"\x00"+e.Name] = e.Passed
	}
	if len(m) != len(b) {
		return false
	}
	for _, e := range b {
		if v, ok := m[e.File+"\x00"+e.Name]; !ok || v != e.Passed {
			return false
		}
	}
	return true
}

// Export writes the tree of a snapshot commit into a new host directory.
func Export(gitDir, commit, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	archive := exec.Command("git", "--git-dir", gitDir, "archive", commit)
	untar := exec.Command("tar", "-x", "-C", dst)
	var errb bytes.Buffer
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return err
	}
	untar.Stdin, archive.Stderr, untar.Stderr = pipe, &errb, &errb
	if err := untar.Start(); err != nil {
		return err
	}
	if err := archive.Run(); err != nil {
		return fmt.Errorf("replay: git archive %s: %w: %s", commit, err, errb.String())
	}
	return untar.Wait()
}

func copyIn(container, src, dst string) error {
	pack := exec.Command("tar", "-C", src, "-c", ".")
	unpack := exec.Command("docker", "exec", "-i", container, "sh", "-c", "mkdir -p "+dst+" && tar -x -C "+dst)
	unpack.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var errb bytes.Buffer
	pipe, err := pack.StdoutPipe()
	if err != nil {
		return err
	}
	unpack.Stdin, pack.Stderr, unpack.Stderr = pipe, &errb, &errb
	if err := unpack.Start(); err != nil {
		return err
	}
	if err := pack.Run(); err != nil {
		return fmt.Errorf("replay: tar: %w: %s", err, errb.String())
	}
	if err := unpack.Wait(); err != nil {
		return fmt.Errorf("replay: copy into container: %w: %s", err, errb.String())
	}
	return nil
}

// NameFilter returns the filter that selects the test cases whose name (the
// innermost name) is leaf.
func NameFilter(leaf string) string {
	return regexp.QuoteMeta(leaf) + "$"
}
