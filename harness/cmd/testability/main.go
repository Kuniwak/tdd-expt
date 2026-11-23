// Command testability measures family F5 of formal-plan.md 3.7 at stage ends
// of trial records: a fixed agent writes tests for the code without the
// subject's tests (assumptions-goal2.md G7, G8), and the tests are measured
// for coverage, quality and fragility (G9 to G11). It appends one JSON line
// per stage to testability.jsonl in each record.
//
// Usage: testability -token-file <file> [-stages 4,19,...] <record dir>...
// Without -stages, every completed stage is measured.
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
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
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
	allow, proxy   []string
	// plan is the plan of stages of the record being measured (its
	// stage-plan.txt); the zero value is stage.Full.
	plan stage.Plan
}

func main() {
	tokenFile := flag.String("token-file", "", "file holding CLAUDE_CODE_OAUTH_TOKEN")
	harness := flag.String("harness", ".", "harness module directory")
	stagesFlag := flag.String("stages", "", "comma-separated stages to measure (default: every completed stage)")
	flag.Parse()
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
	servers, err := oracle.StartAll(oracleDir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		fail(err)
	}
	defer servers.Close()
	t.asks = servers.Asks()
	var only []int
	for _, s := range strings.Split(*stagesFlag, ",") {
		if k, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			only = append(only, k)
		}
	}
	if err := t.run(flag.Args(), only); err != nil {
		fail(err)
	}
}

// run measures each record in turn and stops at the first error.
func (t tool) run(recs []string, only []int) error {
	for _, rec := range recs {
		if err := t.record(rec, only); err != nil {
			return blind.Error(rec, err) // blinding, G42
		}
	}
	return nil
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
	out, err := os.OpenFile(filepath.Join(rec, "testability.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	for i, k := range stages {
		if len(only) > 0 && !slices.Contains(only, k) {
			continue
		}
		row := map[string]any{"stage": k, "time": time.Now().UTC()}
		dir := filepath.Join(scratch, strconv.Itoa(k))
		prepared, written := filepath.Join(dir, "prepared"), filepath.Join(dir, "written")
		if err := testability.Prepare(dirs[i], bodyOf(i), prepared); err != nil {
			return err
		}
		turn, err := t.write(prepared, written, filepath.Join(rec, "testability", strconv.Itoa(k)))
		if err != nil {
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
	agreed, judged, err := testability.QualityIn(t.plan, calls, k, t.asks)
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
