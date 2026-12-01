// Package testability measures family F5 of formal-plan.md 3.7: a fixed
// agent writes tests for the code at a stage end, without the subject's tests,
// under a fixed budget (DR-059, DR-075), and the tests are measured on two
// axes and for fragility:
//   - speed: branch coverage of the body reached by the tests;
//   - quality: among the inputs parse received in passing tests, the share
//     whose acceptance agrees with the stage's requirement (formal-plan.md 1.4);
//   - fragility: the share of the tests passing on the stage's code that fail
//     on the next stage's code.
package testability

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// The limits of one run of the fixed agent (G8 as DR-108 revised it): large
// enough that the agent rarely stops at them, so that the budget does not
// shape the tests. The stops are counted (LimitHit) and reported. The LLM
// coding of cmd/style uses the same limits.
const (
	BudgetUSD = "20"
	MaxWall   = 8 * time.Hour
)

// LimitHit names the limit that stopped a run of the fixed agent, from the
// subtype of its result event and whether the harness stopped it at MaxWall:
// "budget", "wall", or "" when neither did.
func LimitHit(resultSubtype string, stopped bool) string {
	switch {
	case stopped:
		return "wall"
	case resultSubtype == "error_max_budget_usd":
		return "budget"
	}
	return ""
}

// kept are the files besides the body that Prepare keeps (assumptions-goal2.md
// G7): what is needed to install and type-check the body. Everything else the
// subject wrote — tests, test configuration, CLAUDE.md and other notes — is
// left out, so that neither the subject's tests nor its group's instruction
// reach the fixed agent.
var kept = regexp.MustCompile(`^(package\.json|package-lock\.json|tsconfig[^/]*\.json)$`)

// Prepare copies the code at a stage end from src to dst (which must not
// exist): the body files and the files kept by G7.
func Prepare(src string, body []string, dst string) error {
	keep := map[string]bool{}
	for _, b := range body {
		keep[filepath.ToSlash(b)] = true
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !keep[rel] && !kept.MatchString(rel) || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dst, filepath.Dir(rel)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

// Measurer runs measurements in a container of the metrics image, which has
// the instrumenter in instrumentDir.
type Measurer struct {
	replay.Runner
}

const (
	instrumentDir = "/opt/instrument"
	covDir        = "/home/dev/tddexpt-cov"
	parseLog      = "/home/dev/tddexpt-parse.jsonl"
)

// FileCoverage is the part of an istanbul file coverage the measurement uses:
// the counters of each branch path and of each statement.
type FileCoverage struct {
	B map[string][]int `json:"b"`
	S map[string]int   `json:"s"`
}

// Coverage runs the tests of tree with the body instrumented, in whatever
// framework the tests use, and returns the covered and total branches of the
// body. Body files no test loads count with all branches uncovered. With
// vitest, the run uses the forks pool (vitest's default): worker threads are
// terminated without a chance to write their counters. ok is false when no
// process wrote counters, so coverage could not be observed.
func (m Measurer) Coverage(tree string, body []string, f replay.Framework) (covered, total int, ok bool, err error) {
	r, err := m.CoverageAll(tree, body, f)
	return r.BranchesCovered, r.BranchesTotal, r.Observed, err
}

// CoverageResult is what one coverage run observed.
type CoverageResult struct {
	StatementsCovered, StatementsTotal int
	BranchesCovered, BranchesTotal     int
	// Observed is false when no process wrote counters.
	Observed bool
}

// CoverageAll runs the tests as Coverage does and returns every count it
// observed.
func (m Measurer) CoverageAll(tree string, body []string, f replay.Framework) (CoverageResult, error) {
	d, a := m.Trial.Docker, m.Trial.Agent
	if err := m.Load(tree); err != nil {
		return CoverageResult{}, err
	}
	if _, err := d(append([]string{"exec", a, "sh", "-c", "rm -rf " + covDir + " && node " + instrumentDir + "/instrument.mjs " + replay.TreeDir + " " + covDir + ` "$@"`, "sh"}, body...)...); err != nil {
		return CoverageResult{}, fmt.Errorf("testability: instrument: %w", err)
	}
	secs := fmt.Sprint(int(m.Timeout.Seconds()))
	run := []string{"exec", "-w", replay.TreeDir, "-e", "CI=true", a, "timeout", secs, "npm", "test"}
	if f == replay.Vitest {
		run = append(run, "--", "--pool=forks")
	}
	_, _ = d(run...)
	baseline, runs, err := m.readCoverage()
	if err != nil {
		return CoverageResult{}, err
	}
	r := CoverageResult{Observed: len(runs) > 0}
	r.StatementsCovered, r.StatementsTotal = Statements(baseline, runs)
	r.BranchesCovered, r.BranchesTotal = Branches(baseline, runs)
	return r, nil
}

// Statements merges the statement counters of the runs onto the baseline's
// statements and counts the covered ones (DR-106 metric 2).
func Statements(baseline map[string]FileCoverage, runs []map[string]FileCoverage) (covered, total int) {
	for file, base := range baseline {
		for id := range base.S {
			total++
			for _, r := range runs {
				if r[file].S[id] > 0 {
					covered++
					break
				}
			}
		}
	}
	return covered, total
}

// Branches merges the branch counters of the runs onto the baseline's
// branches and counts the covered ones.
func Branches(baseline map[string]FileCoverage, runs []map[string]FileCoverage) (covered, total int) {
	for file, base := range baseline {
		for id, paths := range base.B {
			for i := range paths {
				total++
				for _, r := range runs {
					if c, ok := r[file]; ok && i < len(c.B[id]) && c.B[id][i] > 0 {
						covered++
						break
					}
				}
			}
		}
	}
	return covered, total
}

// TestCoverage is the coverage of the body by one test run on its own.
type TestCoverage struct {
	Name                               string
	BranchesCovered, BranchesTotal     int
	StatementsCovered, StatementsTotal int
}

// PerTestCoverage runs each passing test of tree on its own with the body
// instrumented and returns the branches and statements of the body each
// covered (assumptions-goal2.md G156). Tests are selected by their innermost
// name as in Calls; a run where a selected test failed, or that wrote no
// counters, is left out. Vitest runs in the forks pool, as in Coverage.
func (m Measurer) PerTestCoverage(tree string, body []string, f replay.Framework) ([]TestCoverage, error) {
	d, a := m.Trial.Docker, m.Trial.Agent
	if err := m.Load(tree); err != nil {
		return nil, err
	}
	if _, err := d(append([]string{"exec", a, "sh", "-c", "rm -rf " + covDir + " && node " + instrumentDir + "/instrument.mjs " + replay.TreeDir + " " + covDir + ` "$@"`, "sh"}, body...)...); err != nil {
		return nil, fmt.Errorf("testability: instrument: %w", err)
	}
	var pool []string
	if f == replay.Vitest {
		pool = []string{"--pool=forks"}
	}
	events, ok := m.RunWith(f, "", nil, pool)
	if !ok {
		return nil, nil
	}
	var leaves []string
	for _, e := range events {
		parts := strings.Split(e.Name, " > ")
		if leaf := parts[len(parts)-1]; e.Passed && !slices.Contains(leaves, leaf) {
			leaves = append(leaves, leaf)
		}
	}
	var out []TestCoverage
	for _, leaf := range leaves {
		_, _ = d("exec", a, "sh", "-c", "rm -f "+covDir+"/cov-*.json")
		evs, ok := m.RunWith(f, replay.NameFilter(leaf), nil, pool)
		if !ok || len(evs) == 0 || slices.ContainsFunc(evs, func(e replay.Event) bool { return !e.Passed }) {
			continue
		}
		baseline, runs, err := m.readCoverage()
		if err != nil {
			return nil, err
		}
		if len(runs) == 0 {
			continue
		}
		c := TestCoverage{Name: leaf}
		c.BranchesCovered, c.BranchesTotal = Branches(baseline, runs)
		c.StatementsCovered, c.StatementsTotal = Statements(baseline, runs)
		out = append(out, c)
	}
	return out, nil
}

// readCoverage reads the baseline and the counters the runs wrote.
func (m Measurer) readCoverage() (map[string]FileCoverage, []map[string]FileCoverage, error) {
	out, err := m.Trial.Docker("exec", m.Trial.Agent, "sh", "-c", "cat "+covDir+"/baseline.json; echo; for f in "+covDir+"/cov-*.json; do [ -f \"$f\" ] && cat \"$f\" && echo; done; true")
	if err != nil {
		return nil, nil, fmt.Errorf("testability: read coverage: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var baseline map[string]FileCoverage
	if err := json.Unmarshal([]byte(lines[0]), &baseline); err != nil {
		return nil, nil, fmt.Errorf("testability: baseline: %w", err)
	}
	var runs []map[string]FileCoverage
	for _, l := range lines[1:] {
		var r map[string]FileCoverage
		if json.Unmarshal([]byte(l), &r) == nil {
			runs = append(runs, r)
		}
	}
	return baseline, runs, nil
}

// Call is one call of parse made while a passing test ran.
type Call struct {
	Input    string  `json:"input"`
	Mode     *string `json:"mode"`
	NArgs    int     `json:"nargs"`
	Accepted bool    `json:"accepted"`
}

// Calls runs each passing test of tree on its own, with parse wrapped to log
// its calls, and returns the distinct calls made in runs where every selected
// test passed. Tests are selected by their innermost name; tests sharing it
// run together.
func (m Measurer) Calls(tree string, f replay.Framework) ([]Call, error) {
	d, a := m.Trial.Docker, m.Trial.Agent
	if err := m.Load(tree); err != nil {
		return nil, err
	}
	if _, err := d("exec", a, "node", instrumentDir+"/wrap.mjs", replay.TreeDir); err != nil {
		return nil, fmt.Errorf("testability: wrap: %w", err)
	}
	events, ok := m.Run(f, "", nil)
	if !ok {
		return nil, nil
	}
	var leaves []string
	for _, e := range events {
		parts := strings.Split(e.Name, " > ")
		if leaf := parts[len(parts)-1]; e.Passed && !slices.Contains(leaves, leaf) {
			leaves = append(leaves, leaf)
		}
	}
	seen := map[Call]bool{}
	var calls []Call
	for _, leaf := range leaves {
		_, _ = d("exec", a, "rm", "-f", parseLog)
		evs, ok := m.Run(f, replay.NameFilter(leaf), []string{"TDDEXPT_PARSE_LOG=" + parseLog})
		if !ok || len(evs) == 0 || slices.ContainsFunc(evs, func(e replay.Event) bool { return !e.Passed }) {
			continue
		}
		out, err := d("exec", a, "sh", "-c", "cat "+parseLog+" 2>/dev/null || true")
		if err != nil {
			return nil, err
		}
		calls = appendCalls(calls, seen, out)
	}
	return calls, nil
}

// SuiteCalls runs the whole suite of tree once with parse wrapped to log its
// calls, and returns the distinct calls and the test cases with their
// results. When every test passed, the calls are those Calls would collect
// one test at a time, in one run (DR-106 metric 2, assumption G64).
func (m Measurer) SuiteCalls(tree string, f replay.Framework) ([]Call, []replay.Event, error) {
	d, a := m.Trial.Docker, m.Trial.Agent
	if err := m.Load(tree); err != nil {
		return nil, nil, err
	}
	if _, err := d("exec", a, "node", instrumentDir+"/wrap.mjs", replay.TreeDir); err != nil {
		return nil, nil, fmt.Errorf("testability: wrap: %w", err)
	}
	_, _ = d("exec", a, "rm", "-f", parseLog)
	events, ok := m.Run(f, "", []string{"TDDEXPT_PARSE_LOG=" + parseLog})
	if !ok {
		return nil, nil, nil
	}
	out, err := d("exec", a, "sh", "-c", "cat "+parseLog+" 2>/dev/null || true")
	if err != nil {
		return nil, nil, err
	}
	return appendCalls(nil, map[Call]bool{}, out), events, nil
}

// appendCalls appends the calls logged in out that are not in seen yet.
func appendCalls(calls []Call, seen map[Call]bool, out string) []Call {
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		var c Call
		if json.Unmarshal([]byte(l), &c) != nil {
			continue
		}
		key := c
		key.Mode = nil
		if c.Mode != nil {
			s := *c.Mode
			key.Input += "\x00" + s // distinct per mode; Mode itself is a pointer
		}
		if !seen[key] {
			seen[key] = true
			calls = append(calls, c)
		}
	}
	return calls
}

var modes = map[string]requirement.Mode{"jsdoc": requirement.ModeJSDoc, "closure": requirement.ModeClosure, "typescript": requirement.ModeTS}

// Quality counts the calls whose acceptance agrees with the requirement of
// the stage (formal-plan.md 1.4) among the calls the requirement decides.
// A call with a second argument other than a mode string, or with a mode
// before the mode stage, is not decided.
func Quality(calls []Call, k int, asks oracle.Asks) (agreed, judged int, err error) {
	return QualityIn(stage.Full, calls, k, asks)
}

// QualityIn counts as Quality does, with the requirement of stage k of the
// plan; a call in a mode the plan does not have is not decided.
func QualityIn(p stage.Plan, calls []Call, k int, asks oracle.Asks) (agreed, judged int, err error) {
	agreed, judged, _, _, err = quality(p, calls, k, asks, false, false)
	return agreed, judged, err
}

// QualitySkipping counts as QualityIn does, but leaves out a call whose
// input the oracles fail on, or the recognizer does not decide within
// RecognizeLimit, as a precondition violation that allows any behavior, and
// returns how many it left out (the sensitivity analysis of DR-128 and its
// addendum).
// RecognizeLimit is how long QualitySkipping lets the recognizer search, as
// long as an oracle is given to answer (DR-128, addendum).
var RecognizeLimit = 30 * time.Second

func QualitySkipping(p stage.Plan, calls []Call, k int, asks oracle.Asks) (agreed, judged, skipped int, err error) {
	agreed, judged, unrecognized, unanswered, err := quality(p, calls, k, asks, true, true)
	return agreed, judged, unrecognized + unanswered, err
}

// QualitySkippingEach counts as QualitySkipping does, but returns apart how
// many calls it left out because the recognizer did not decide the input
// within RecognizeLimit and how many because the oracles failed on it (the
// subject's own tests, DR-141 and DR-143). The oracles should restart after a
// failure (oracle.Restarting). memo keeps what the recognizer decided for
// each input, so that an input that recurs at a later stage is searched once
// (G161). It asks the oracles first and does not run the recognizer on an
// input every oracle rejects, whose requirement is reject whatever the
// recognizer would say (DR-144).
func QualitySkippingEach(p stage.Plan, calls []Call, k int, asks oracle.Asks, memo *Recognitions) (agreed, judged, unrecognized, unanswered int, err error) {
	return qualityWith(p, calls, k, asks, true, true, memo, true)
}

// Recognitions keeps, per input, what generator.RecognizeWithin decided for
// it within RecognizeLimit (G161), and counts the inputs it searched, those
// it did not decide in time, and those it answered from what it kept. A nil
// *Recognitions keeps nothing.
type Recognitions struct {
	mu                         sync.Mutex
	kept                       map[string]recognition
	searched, timedOut, reused int
}

type recognition struct {
	use           []requirement.Element
	generated, ok bool
}

// NewRecognitions returns an empty Recognitions.
func NewRecognitions() *Recognitions {
	return &Recognitions{kept: map[string]recognition{}}
}

// Counts returns how many inputs were searched, how many of them the
// recognizer did not decide in time, and how many were answered from what
// was kept.
func (m *Recognitions) Counts() (searched, timedOut, reused int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.searched, m.timedOut, m.reused
}

func (m *Recognitions) within(x string) ([]requirement.Element, bool, bool) {
	if m == nil {
		return generator.RecognizeWithin(x, RecognizeLimit)
	}
	m.mu.Lock()
	r, ok := m.kept[x]
	if ok {
		m.reused++
	}
	m.mu.Unlock()
	if ok {
		return r.use, r.generated, r.ok
	}
	use, generated, decided := generator.RecognizeWithin(x, RecognizeLimit)
	m.mu.Lock()
	m.kept[x] = recognition{use, generated, decided}
	m.searched++
	if !decided {
		m.timedOut++
	}
	m.mu.Unlock()
	return use, generated, decided
}

func quality(p stage.Plan, calls []Call, k int, asks oracle.Asks, skip, skipOracle bool) (agreed, judged, unrecognized, unanswered int, err error) {
	return qualityWith(p, calls, k, asks, skip, skipOracle, nil, false)
}

func qualityWith(p stage.Plan, calls []Call, k int, asks oracle.Asks, skip, skipOracle bool, memo *Recognitions, oracleFirst bool) (agreed, judged, unrecognized, unanswered int, err error) {
	for _, c := range calls {
		mode := requirement.ModeNone
		if c.NArgs >= 2 {
			if c.Mode == nil {
				continue
			}
			m, ok := modes[*c.Mode]
			if !ok || k < stage.Mode || !slices.Contains(requirement.Modes(p), m) {
				continue
			}
			mode = m
		}
		var v requirement.Verdicts
		asked := false
		if oracleFirst {
			if v, err = asks.Judge(c.Input); err != nil && skipOracle {
				unanswered++
				continue
			}
			if err != nil {
				return 0, 0, 0, 0, err
			}
			asked = true
		}
		var use []requirement.Element
		var generated bool
		switch {
		case asked && v.RejectedByAll():
			// The requirement is reject whatever the recognizer would say
			// (DR-144).
		case skip:
			var ok bool
			if use, generated, ok = memo.within(c.Input); !ok {
				unrecognized++
				continue
			}
		default:
			use, generated = generator.Recognize(c.Input)
		}
		if !asked {
			if v, err = asks.Judge(c.Input); err != nil && skipOracle {
				unanswered++
				continue
			}
			if err != nil {
				return 0, 0, 0, 0, err
			}
		}
		req := requirement.Decide(requirement.Input{Plan: p, Stage: k, Mode: mode, Generated: generated, Use: use, Verdicts: v})
		if req == requirement.None {
			continue
		}
		judged++
		if (req == requirement.Accept) == c.Accepted {
			agreed++
		}
	}
	return agreed, judged, unrecognized, unanswered, nil
}

// Fragility runs the tests of tree (the tests written for stage k's code)
// against the next stage's body and returns how many of the tests passing on
// stage k's code fail or no longer run.
func (m Measurer) Fragility(tree string, body []string, next string, nextBody []string, f replay.Framework, scratch string) (broken, passing int, err error) {
	if err := m.Load(tree); err != nil {
		return 0, 0, err
	}
	before, ok := m.Run(f, "", nil)
	if !ok {
		return 0, 0, nil
	}
	swapped := filepath.Join(scratch, "next")
	if err := os.RemoveAll(swapped); err != nil {
		return 0, 0, err
	}
	if err := CopyTree(tree, swapped); err != nil {
		return 0, 0, err
	}
	for _, b := range body {
		_ = os.Remove(filepath.Join(swapped, b))
	}
	for _, b := range nextBody {
		data, err := os.ReadFile(filepath.Join(next, b))
		if err != nil {
			return 0, 0, err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(swapped, b)), 0o755); err != nil {
			return 0, 0, err
		}
		if err := os.WriteFile(filepath.Join(swapped, b), data, 0o644); err != nil {
			return 0, 0, err
		}
	}
	if err := m.Load(swapped); err != nil {
		return 0, 0, err
	}
	after, _ := m.Run(f, "", nil)
	passedAfter := map[string]bool{}
	for _, e := range after {
		passedAfter[e.File+"\x00"+e.Name] = e.Passed
	}
	for _, e := range before {
		if !e.Passed {
			continue
		}
		passing++
		if !passedAfter[e.File+"\x00"+e.Name] {
			broken++
		}
	}
	return broken, passing, nil
}

// CopyTree copies the files of src to dst, without node_modules, .git and
// symbolic links.
func CopyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

// Ratio returns a/b, or NaN when b is 0.
func Ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}
