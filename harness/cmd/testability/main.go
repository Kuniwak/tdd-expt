// Command testability measures family F5 of formal-plan.md 3.7 at stage ends
// of trial records: a fixed agent writes tests for the code without the
// subject's tests (assumptions-goal2.md G7, G8), and the tests are measured
// for coverage, quality and fragility (G9 to G11). It appends one JSON line
// per stage to testability.jsonl in each record.
//
// Usage: testability -token-file <file> [-stages 4,19,...] [-stop-on YYYY-MM-DD] <record dir>...
// Without -stages, every completed stage is measured. The records are
// measured in the order of their pair numbers; with -stop-on, no record is
// started on or after that day (local time), and the records and pairs left
// unmeasured are counted on the standard error: they are missing (DR-116,
// decision 2: three days before the main experiment's deadline). A record
// reaching that day between its stages stops there and is counted too.
// A record whose measurement fails with an error is missing for its pair
// from the stage that failed on; the stages measured before it are kept:
// the error is kept in testability-error.txt of the record, the
// measurement goes on to the next record, and the records and pairs that
// failed are counted on the standard error. Run again, the tool skips the
// stages already in testability.jsonl and the records that failed, so that
// it resumes where it stopped (assumptions G118, G119).
//
// With -remeasure-unobserved, the tool runs no fixed agent: it measures
// again, once, the coverage, quality and fragility of the rows whose
// coverage was not observed or whose tests logged no call of parse, from the
// tests kept under testability/<stage>/written, and
// rewrites the rows file with those rows marked "remeasured" (DR-136).
//
// Run it only while no trial runs: it uses the host's CPU and the plan's
// usage (formal-plan.md 3.6).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

const (
	model = "claude-opus-5-5"
	// Message is the fixed request to the fixed agent (G8).
	Message = "`src/index.ts` が export する `parse` のテストを書いてください。"
)

type tool struct {
	harness, token string
	asks           oracle.Asks
	// oracles starts the servers of one record's measurement (DR-126).
	oracles      startOracles
	allow, proxy []string
	// plan is the plan of stages of the record being measured (its
	// stage-plan.txt); the zero value is stage.Full.
	plan stage.Plan
	// stopAt is when no more record is started; zero never stops.
	stopAt time.Time
	// precondition leaves out the inputs the oracles fail on, as
	// precondition violations, and keeps the rows and errors apart from the
	// primary ones (the sensitivity analysis of DR-128).
	precondition bool
}

// rowsName is the file of a record that the rows go to.
func (t tool) rowsName() string {
	if t.precondition {
		return "testability-precondition.jsonl"
	}
	return "testability.jsonl"
}

// errorName is the file of a record that keeps its measurement's error.
func (t tool) errorName() string {
	if t.precondition {
		return "testability-precondition-error.txt"
	}
	return errorFile
}

func main() {
	tokenFile := flag.String("token-file", "", "file holding CLAUDE_CODE_OAUTH_TOKEN")
	harness := flag.String("harness", ".", "harness module directory")
	stagesFlag := flag.String("stages", "", "comma-separated stages to measure (default: every completed stage)")
	precondition := flag.Bool("precondition", false, "leave out the inputs the oracles fail on as precondition violations, writing testability-precondition.jsonl (the sensitivity analysis of DR-128); give it only the records the primary measurement left missing")
	remeasureFlag := flag.Bool("remeasure-unobserved", false, "measure again, once, the coverage, quality and fragility of the rows whose coverage was not observed or whose tests logged no call of parse, from the tests kept in the record, without the fixed agent (DR-136); the rows before it go to <rows>-before-dr136.jsonl")
	stopOn := flag.String("stop-on", "", "YYYY-MM-DD: start no record or stage on or after this day, local time (DR-116: three days before the deadline)")
	flag.Parse()
	stopAt, err := stopTime(*stopOn)
	if err != nil {
		fail(err)
	}
	tok, err := os.ReadFile(*tokenFile)
	if err != nil {
		fail(err)
	}
	t := tool{harness: *harness, token: strings.TrimSpace(string(tok)),
		allow: readDomains(filepath.Join(*harness, "env", "allow-domains.txt")), proxy: readDomains(filepath.Join(*harness, "env", "proxy-domains.txt"))}
	oracleDir, err := filepath.Abs(filepath.Join(*harness, "oracle"))
	if err != nil {
		fail(err)
	}
	t.oracles = func() (oracle.Asks, func() error, error) {
		servers, err := oracle.StartAll(oracleDir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
		if err != nil {
			return oracle.Asks{}, nil, err
		}
		return servers.Asks(), servers.Close, nil
	}
	t.precondition = *precondition
	if t.precondition {
		start := t.oracles
		t.oracles = func() (oracle.Asks, func() error, error) {
			r, err := newRestarting(start)
			if err != nil {
				return oracle.Asks{}, nil, err
			}
			return r.Asks(), r.Close, nil
		}
	}
	var only []int
	for _, s := range strings.Split(*stagesFlag, ",") {
		if k, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			only = append(only, k)
		}
	}
	t.stopAt = stopAt
	if *remeasureFlag {
		t.runRemeasure(flag.Args())
		return
	}
	t.run(flag.Args(), only)
}

// run measures the records in the order of their pairs (schedule). A
// record whose measurement fails is missing for its pair from the stage
// that failed on, and the measurement goes on (G118). The records that
// failed or were left at the stop time are counted on the standard error,
// without their names or groups.
func (t tool) run(recs []string, only []int) {
	left, failed := schedule(recs, t.stopAt, time.Now, func(rec string) error {
		return onceIn(rec, t.errorName(), func(rec string) error {
			return withOracles(t.oracles, func(asks oracle.Asks) error {
				t.asks = asks
				return t.record(rec, only)
			})
		})
	})
	report(os.Stderr, t.stopAt, left, failed)
}

// runRemeasure measures again the unobserved rows of the records (DR-136).
// A record that fails keeps its error in testability-dr136-error.txt and is
// not measured again; its rows stay as they were measured.
func (t tool) runRemeasure(recs []string) {
	failed := 0
	for _, rec := range recs {
		err := onceIn(rec, "testability-dr136-error.txt", func(rec string) error {
			return withOracles(t.oracles, func(asks oracle.Asks) error {
				t.asks = asks
				return t.remeasure(rec)
			})
		})
		if err != nil {
			failed++
		}
	}
	fmt.Fprintf(os.Stderr, "testability: remeasure: %d of %d records failed\n", failed, len(recs))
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
	bodyOf := func(i int) []string {
		var b []string
		for _, f := range statics[i].Files {
			b = append(b, f.Path)
		}
		return b
	}
	scratch, err := os.MkdirTemp("", "testability-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	rows := filepath.Join(rec, t.rowsName())
	measured, err := measuredStages(rows)
	if err != nil {
		return err
	}
	out, err := openRows(rows)
	if err != nil {
		return err
	}
	defer out.Close()
	for i, k := range stages {
		switch stepAt(k, only, measured, time.Now(), t.stopAt) {
		case skipStage:
			continue
		case stopRecord:
			return errStopped
		}
		row := map[string]any{"stage": k, "time": time.Now().UTC()}
		dir := filepath.Join(scratch, strconv.Itoa(k))
		prepared, written := filepath.Join(dir, "prepared"), filepath.Join(dir, "written")
		if err := testability.Prepare(dirs[i], bodyOf(i), prepared); err != nil {
			return err
		}
		keep := filepath.Join(rec, "testability", strconv.Itoa(k))
		turn, err := t.write(prepared, written, keep)
		if err != nil {
			return err
		}
		if err := keepWritten(written, keep); err != nil {
			return err
		}
		row["tokens"], row["reported_cost"], row["agent_wall_s"], row["completed"] = turn.Tokens, turn.ReportedCost, turn.Wall.Seconds(), turn.Completed
		// The stops at the limits of G8 are reported (DR-108); the tests
		// written until the stop are measured as they are.
		row["limit_hit"] = testability.LimitHit(turn.ResultSubtype, turn.Stopped)
		start := time.Now()
		var next string
		var nextBody []string
		if followedByNext(t.plan, stages, i) {
			next, nextBody = dirs[i+1], bodyOf(i+1)
		}
		if err := t.measure(written, bodyOf(i), next, nextBody, k, row, dir); err != nil {
			return err
		}
		row["measure_wall_s"] = time.Since(start).Seconds()
		b, _ := json.Marshal(row)
		if _, err := out.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

// keepWritten keeps the tests the fixed agent wrote (without node_modules
// and .git) under keep/written, for the per-test coverage of
// assumptions-goal2.md G156 and G157. The rows measured are not changed.
func keepWritten(written, keep string) error {
	return testability.CopyTree(written, filepath.Join(keep, "written"))
}

// write lets the fixed agent write tests in a fresh environment and copies
// the result (without node_modules) to written. The transcript is kept in
// keep.
// followedByNext reports whether the stage end after stages[i] is that of
// the plan's next stage, whose implementation the tests' fragility is
// measured against.
func followedByNext(p stage.Plan, stages []int, i int) bool {
	k := stages[i]
	return i+1 < len(stages) && k != p.Last() && stages[i+1] == p.Next(k)
}

func (t tool) write(prepared, written, keep string) (session.Turn, error) {
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return session.Turn{}, err
	}
	tr, err := env.Up(env.LocalDocker, t.allow, t.proxy)
	if err != nil {
		return session.Turn{}, err
	}
	defer tr.Down()
	if err := env.CopyIn(tr.Agent, prepared, env.WorkDir); err != nil {
		return session.Turn{}, err
	}
	transcript, err := os.Create(filepath.Join(keep, "transcript.jsonl"))
	if err != nil {
		return session.Turn{}, err
	}
	defer transcript.Close()
	stderr, err := os.Create(filepath.Join(keep, "stderr.log"))
	if err != nil {
		return session.Turn{}, err
	}
	defer stderr.Close()
	spec := session.Spec{
		Command: "docker", Args: []string{"exec", "-i", "-e", "CLAUDE_CODE_OAUTH_TOKEN", tr.Agent, "claude", "--strict-mcp-config", "--max-budget-usd", testability.BudgetUSD},
		Dir: keep, Env: append(os.Environ(), "CLAUDE_CODE_OAUTH_TOKEN="+t.token, "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Model: model, ToolLimit: 60 * time.Second, KillGrace: 10 * time.Second, Transcript: transcript, Stderr: stderr,
		Signal: func(pgid int, sig syscall.Signal) {
			name := map[syscall.Signal]string{syscall.SIGINT: "-INT", syscall.SIGKILL: "-KILL"}[sig]
			_, _ = tr.Docker("exec", tr.Agent, "pkill", name, "-f", "claude --strict-mcp-config")
			if sig == syscall.SIGKILL {
				session.LocalSignal(pgid, sig)
			}
		},
	}
	turn, err := spec.Run("", Message, testability.MaxWall)
	if err != nil {
		return turn, err
	}
	if err := tr.CopyOut(env.WorkDir, written); err != nil {
		return turn, err
	}
	for _, d := range []string{"node_modules", ".git"} {
		if err := os.RemoveAll(filepath.Join(written, d)); err != nil {
			return turn, err
		}
	}
	return turn, nil
}

func (t tool) measure(written string, body []string, next string, nextBody []string, k int, row map[string]any, scratch string) error {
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
	script := ""
	if b, err := os.ReadFile(filepath.Join(written, "package.json")); err == nil {
		var pj struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(b, &pj) == nil {
			script = pj.Scripts["test"]
		}
	}
	f := replay.Detect(script)
	row["framework"] = f
	covered, total, ok, err := m.Coverage(written, body, f)
	if err != nil {
		return err
	}
	row["branches_covered"], row["branches_total"], row["coverage_observed"] = covered, total, ok
	if f != replay.NodeTest && f != replay.Vitest {
		return nil
	}
	calls, err := m.Calls(written, f)
	if err != nil {
		return err
	}
	var agreed, judged, skipped int
	if t.precondition {
		agreed, judged, skipped, err = testability.QualitySkipping(t.plan, calls, k, t.asks)
		row["oracle_skipped"] = skipped
	} else {
		agreed, judged, err = testability.QualityIn(t.plan, calls, k, t.asks)
	}
	if err != nil {
		return err
	}
	row["calls"], row["quality_agreed"], row["quality_judged"] = len(calls), agreed, judged
	if next != "" {
		broken, passing, err := m.Fragility(written, body, next, nextBody, f, scratch)
		if err != nil {
			return err
		}
		row["fragile_broken"], row["fragile_passing"] = broken, passing
	}
	return nil
}

// startOracles starts the oracle servers and returns their asks and what
// closes them.
type startOracles func() (oracle.Asks, func() error, error)

// withOracles measures with oracle servers of the measurement's own, closed
// after it: an oracle killed for not answering stays broken, which must not
// fail the records measured after it (DR-126). An error closing the servers
// does not fail a measurement that got its answers.
func withOracles(start startOracles, measure func(oracle.Asks) error) error {
	asks, closeAll, err := start()
	if err != nil {
		return err
	}
	defer func() { _ = closeAll() }()
	return measure(asks)
}

// restarting holds oracle servers that are started afresh before the next
// question once one of them failed: a client of a failed server stays
// broken, and the sensitivity analysis of DR-128 leaves out only the input
// the oracles failed on, not the inputs after it.
type restarting struct {
	start    startOracles
	asks     oracle.Asks
	closeAll func() error
	broken   bool
}

func newRestarting(start startOracles) (*restarting, error) {
	asks, closeAll, err := start()
	if err != nil {
		return nil, err
	}
	return &restarting{start: start, asks: asks, closeAll: closeAll}, nil
}

// Asks returns the asks of the servers, restarted after a failure.
func (r *restarting) Asks() oracle.Asks {
	var out oracle.Asks
	for d := range out {
		out[d] = func(in string) (bool, error) {
			if r.broken {
				_ = r.closeAll()
				asks, closeAll, err := r.start()
				if err != nil {
					return false, err
				}
				r.asks, r.closeAll, r.broken = asks, closeAll, false
			}
			ok, err := r.asks[d](in)
			if err != nil {
				r.broken = true
			}
			return ok, err
		}
	}
	return out
}

// Close closes the servers.
func (r *restarting) Close() error { return r.closeAll() }
