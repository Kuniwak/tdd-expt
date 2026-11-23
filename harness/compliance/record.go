package compliance

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Turn is what the judgment needs from one entry of turns.jsonl.
type Turn struct {
	Stage     int
	ToolCalls map[string]bool
	// CEs are the counterexamples this turn's scoring returned, in order
	// (empty when the turn was not scored or passed).
	CEs []protocol.Counterexample
}

// ReadTurns reads turns.jsonl.
func ReadTurns(path string) ([]Turn, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Turn
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		var e trial.Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, err
		}
		t := Turn{Stage: e.Stage, ToolCalls: map[string]bool{}}
		for _, c := range e.Turn.ToolCalls {
			t.ToolCalls[c.ID] = true
		}
		if e.Result != nil {
			t.CEs = e.Result.Counterexamples()
		}
		out = append(out, t)
	}
	return out, sc.Err()
}

// Event is a harness event (formal-plan.md 1.12, DR-097): the request of a
// stage, or new counterexamples. CEs is empty for a request.
type Event struct {
	Turn  int // index of the turn the event's message started
	Stage int
	CEs   []protocol.Counterexample
}

// Events lists the harness events of a trial. A request is the first turn of
// a stage. A counterexample event is the turn after a scoring that returned a
// counterexample not among those of the last counterexample event of the
// stage; the event holds every counterexample that scoring returned. Sending
// again the same counterexamples, or some of them (DR-096, G58, G60), is not
// a new event. A counterexample without an input (parse uncallable) changes no
// requirement and is not an event (assumptions-goal2.md G19).
func Events(turns []Turn) []Event {
	var out []Event
	var last []protocol.Counterexample
	for i, t := range turns {
		if i == 0 || t.Stage != turns[i-1].Stage {
			out = append(out, Event{Turn: i, Stage: t.Stage})
			last = nil
			continue
		}
		var ces []protocol.Counterexample
		for _, ce := range turns[i-1].CEs {
			if ce.Outcome != protocol.Uncallable {
				ces = append(ces, ce)
			}
		}
		if len(ces) == 0 || subset(ces, last) {
			continue
		}
		out = append(out, Event{Turn: i, Stage: t.Stage, CEs: ces})
		last = ces
	}
	return out
}

// subset reports whether every counterexample of a is in b.
func subset(a, b []protocol.Counterexample) bool {
	for _, ce := range a {
		if !slices.Contains(b, ce) {
			return false
		}
	}
	return true
}

// Snapshot is one snapshot commit with the turn it was taken in.
type Snapshot struct {
	Commit string
	Turn   int
}

// Ordered returns the snapshot commits in order, each with the index of the
// turn whose tool call it follows. A commit whose tool call id is in no turn
// keeps the turn of the snapshot before it.
func (s Snapshots) Ordered(turns []Turn) ([]Snapshot, error) {
	out, err := s.git("log", "--all", "--reverse", "--format=%H %s")
	if err != nil {
		return nil, err
	}
	turnOf := map[string]int{}
	for i, t := range turns {
		for id := range t.ToolCalls {
			turnOf[id] = i
		}
	}
	var snaps []Snapshot
	cur := 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if i, ok := turnOf[f[1]]; ok {
			cur = i
		}
		snaps = append(snaps, Snapshot{Commit: f[0], Turn: cur})
	}
	return snaps, nil
}

var (
	codeFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	// vitestInclude is vitest's default include pattern for test files.
	vitestInclude   = regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$`)
	vitestConfig    = regexp.MustCompile(`^vite(st)?\.config\.[cm]?[jt]s$`)
	globalsOn       = regexp.MustCompile(`globals\s*:\s*true`)
	frameworkImport = regexp.MustCompile(`(?:from\s*|import\s*\(\s*|require\s*\(\s*|import\s+)['"](?:node:test|vitest)['"]`)
)

// ImportsFramework reports whether source code imports node:test or vitest
// (DR-098). Subpaths such as "vitest/config" are not test frameworks.
func ImportsFramework(source string) bool { return frameworkImport.MatchString(source) }

// isCode reports whether a path is a code file outside node_modules.
func isCode(path string) bool {
	return codeFile.MatchString(path) && !strings.Contains(path, "node_modules/")
}

// IsTestFile reports whether a file is a test file in the sense of DR-098
// and assumption G32: a code file outside node_modules that imports node:test
// or vitest, or, when the vitest configuration turns on globals, one that
// matches vitest's default include pattern.
func IsTestFile(path, source string, globals bool) bool {
	return isCode(path) && ((globals && vitestInclude.MatchString(path)) || ImportsFramework(source))
}

// GlobalsOn reports whether a file at the root of the subject is a vitest or
// vite configuration that turns on globals (assumption G32).
func GlobalsOn(name string, content []byte) bool {
	return vitestConfig.MatchString(name) && globalsOn.Match(content)
}

// TestChange reports whether a snapshot commit added, changed, or deleted a
// code file outside node_modules that imports node:test or vitest, before or
// after the change (DR-098).
func (s Snapshots) TestChange(commit string) (bool, error) {
	paths, err := s.Changed(commit)
	if err != nil {
		return false, err
	}
	globals := s.vitestGlobals(commit)
	for _, p := range paths {
		if !isCode(p) {
			continue
		}
		if globals && vitestInclude.MatchString(p) {
			return true, nil
		}
		for _, rev := range []string{commit, commit + "^"} {
			out, err := exec.Command("git", "--git-dir", s.GitDir, "show", rev+":"+p).Output()
			if err == nil && ImportsFramework(string(out)) {
				return true, nil
			}
		}
	}
	return false, nil
}

// vitestGlobals reports whether a vitest or vite configuration at the root of
// the commit turns on globals, which lets test files use the test functions
// without importing vitest (assumption G32).
func (s Snapshots) vitestGlobals(commit string) bool {
	out, err := s.git("ls-tree", "--name-only", commit)
	if err != nil {
		return false
	}
	for _, name := range strings.Fields(out) {
		if !vitestConfig.MatchString(name) {
			continue
		}
		b, err := exec.Command("git", "--git-dir", s.GitDir, "show", commit+":"+name).Output()
		if err == nil && GlobalsOn(name, b) {
			return true
		}
	}
	return false
}

// File reads a file of a snapshot; rev is a commit, or a commit with "^"
// for the snapshot before it.
func (s Snapshots) File(rev, p string) (string, bool) {
	out, err := exec.Command("git", "--git-dir", s.GitDir, "show", rev+":"+p).Output()
	return string(out), err == nil
}

// Edits reports whether a snapshot added, changed, or deleted a code file
// outside node_modules (an edit of DR-106 metric 6), and whether one of
// them is a body file, reachable from src/index.ts before or after the
// change (metric 7, assumption G63).
func (s Snapshots) Edits(commit string) (code, body bool, err error) {
	paths, err := s.Changed(commit)
	if err != nil {
		return false, false, err
	}
	var changed []string
	for _, p := range paths {
		if isCode(p) {
			changed = append(changed, p)
		}
	}
	if len(changed) == 0 {
		return false, false, nil
	}
	for _, rev := range []string{commit, commit + "^"} {
		files := BodyFiles(func(p string) (string, bool) { return s.File(rev, p) })
		if slices.ContainsFunc(changed, func(p string) bool { return files[p] }) {
			return true, true, nil
		}
	}
	return true, false, nil
}
