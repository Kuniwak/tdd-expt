// Command subjecttests measures the quality of the subject's own tests at
// the completed stages of trial records (DR-106 metric 2, assumption G64):
// the statement and branch coverage of the body (G1) by the subject's tests
// (measured as in G9), and the correctness of what the tests expect of
// parse: among the calls of parse made in passing tests, the share whose
// acceptance agrees with the stage's requirement (measured as in G10). It
// writes one JSON line per stage to subject-tests.jsonl in each record.
//
// Usage: subjecttests -harness . [-stages 4,19,...] <record dir>...
// Without -stages, every completed stage is measured. It uses no tokens.
// Run it only while no trial runs (formal-plan.md 3.6).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

// status tells a stage end without test files (G53) from one whose tests
// npm test cannot run, one whose framework the reporters do not support
// (coverage only, as in G10), and one measured on both axes.
func status(testFiles int, f replay.Framework) string {
	switch {
	case testFiles == 0:
		return "none"
	case f == replay.NoTests:
		return "unrunnable"
	case f == replay.Unsupported:
		return "coverage-only"
	}
	return "measured"
}

func allPassed(events []replay.Event) bool {
	p, f := tally(events)
	return p > 0 && f == 0
}

func tally(events []replay.Event) (passed, failed int) {
	for _, e := range events {
		if e.Passed {
			passed++
		} else {
			failed++
		}
	}
	return passed, failed
}

type tool struct {
	harness      string
	asks         oracle.Asks
	allow, proxy []string
	// plan is the plan of stages of the record being measured (its
	// stage-plan.txt); the zero value is stage.Full.
	plan stage.Plan
	// memo keeps the recognizer's decisions over the stages of a run (G161).
	memo *testability.Recognitions
}

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	stagesFlag := flag.String("stages", "", "comma-separated stages to measure (default: every completed stage)")
	flag.Parse()
	t := tool{harness: *harness, allow: readDomains(filepath.Join(*harness, "env", "allow-domains.txt")), proxy: readDomains(filepath.Join(*harness, "env", "proxy-domains.txt"))}
	oracleDir, err := filepath.Abs(filepath.Join(*harness, "oracle"))
	if err != nil {
		fail(err)
	}
	// Servers restarted after a failure, so that an input the oracles do not
	// answer leaves out only that input (DR-141).
	servers, err := oracle.NewRestarting(func() (oracle.Asks, func() error, error) {
		s, err := oracle.StartAll(oracleDir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
		if err != nil {
			return oracle.Asks{}, nil, err
		}
		return s.Asks(), s.Close, nil
	})
	if err != nil {
		fail(err)
	}
	defer servers.Close()
	t.asks = servers.Asks()
	t.memo = testability.NewRecognitions()
	go heartbeat(t.memo, 10*time.Minute)
	var only []int
	for _, s := range strings.Split(*stagesFlag, ",") {
		if k, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			only = append(only, k)
		}
	}
	for _, rec := range flag.Args() {
		if err := t.record(rec, only); err != nil {
			// Name the record by pair and attempt only (blinding, G42).
			fail(blind.Error(rec, err))
		}
	}
}

// heartbeat prints, every period, how many test inputs the recognizer has
// searched, not decided in time, and answered from what it kept, over all
// records together (no record name or group, G42).
func heartbeat(memo *testability.Recognitions, period time.Duration) {
	for range time.Tick(period) {
		searched, timedOut, reused := memo.Counts()
		fmt.Fprintf(os.Stderr, "progress: %s searched %d, timed out %d, reused %d\n", time.Now().Format("15:04"), searched, timedOut, reused)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

func readDomains(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		fail(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(strings.SplitN(line, "#", 2)[0]); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

func (t tool) record(rec string, only []int) error {
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return err
	}
	if t.plan, err = stage.RecordPlan(rec); err != nil {
		return err
	}
	script, _ := filepath.Abs(filepath.Join(t.harness, "metrics", "static.mjs"))
	statics, err := metrics.RunStatic(env.AgentImage, script, dirs)
	if err != nil {
		return err
	}
	tr, err := env.UpImage(env.LocalDocker, "tdd-expt-metrics:latest", t.allow, t.proxy)
	if err != nil {
		return err
	}
	defer tr.Down()
	reporters, _ := filepath.Abs(filepath.Join(t.harness, "replay", "reporters"))
	m := testability.Measurer{Runner: replay.Runner{Trial: tr, ReportersDir: reporters, Timeout: 120 * time.Second}}
	if err := m.Prepare(); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "subjecttests-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	var rows []byte
	for i, k := range stages {
		if len(only) > 0 && !slices.Contains(only, k) {
			continue
		}
		var body []string
		for _, f := range statics[i].Files {
			body = append(body, f.Path)
		}
		// The scoring copy holds the scorer's .mjs twins, which vitest would
		// load in place of the subject's .ts files (DR-145).
		tree := filepath.Join(scratch, strconv.Itoa(k))
		if err := metrics.CopyWithoutTwins(dirs[i], tree); err != nil {
			return fmt.Errorf("stage %d: %w", k, err)
		}
		row, err := t.measure(m, tree, body, k)
		if err != nil {
			return fmt.Errorf("stage %d: %w", k, err)
		}
		b, _ := json.Marshal(row)
		rows = append(append(rows, b...), '\n')
	}
	return os.WriteFile(filepath.Join(rec, "subject-tests.jsonl"), rows, 0o644)
}

func (t tool) measure(m testability.Measurer, dir string, body []string, k int) (map[string]any, error) {
	units, err := metrics.CountTests(dir)
	if err != nil {
		return nil, err
	}
	script := ""
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var pj struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(b, &pj) == nil {
			script = pj.Scripts["test"]
		}
	}
	f := replay.Detect(script)
	st := status(units.Files, f)
	row := map[string]any{"stage": k, "test_files": units.Files, "test_cases": units.Cases, "framework": f, "status": st}
	if st == "none" || st == "unrunnable" {
		return row, nil
	}
	cov, err := m.CoverageAll(dir, body, f)
	if err != nil {
		return nil, err
	}
	row["statements_covered"], row["statements_total"] = cov.StatementsCovered, cov.StatementsTotal
	row["branches_covered"], row["branches_total"], row["coverage_observed"] = cov.BranchesCovered, cov.BranchesTotal, cov.Observed
	if st != "measured" {
		return row, nil
	}
	calls, events, err := m.SuiteCalls(dir, f)
	if err != nil {
		return nil, err
	}
	row["tests_passed"], row["tests_failed"] = tally(events)
	row["calls_from"] = "suite"
	if !allPassed(events) {
		// Some test failed (or none ran): collect the calls one passing
		// test at a time, as G10 does.
		if calls, err = m.Calls(dir, f); err != nil {
			return nil, err
		}
		row["calls_from"] = "per-test"
	}
	agreed, judged, unrecognized, unanswered, err := testability.QualitySkippingEach(t.plan, calls, k, t.asks, t.memo)
	if err != nil {
		return nil, err
	}
	row["calls"], row["expect_agreed"], row["expect_judged"] = len(calls), agreed, judged
	row["oracle_skipped"] = unanswered      // inputs the oracles did not answer (DR-141)
	row["recognize_skipped"] = unrecognized // inputs the recognizer did not decide in time (DR-143)
	return row, nil
}
