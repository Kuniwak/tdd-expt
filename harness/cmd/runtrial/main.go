// Command runtrial runs one trial in the container environment
// (formal-plan.md 1.7-1.12, 3.1, 3.6) and records it.
//
// Exit status: 0 when the trial completed or was truncated, 2 on a
// harness-side fault (formal-plan.md 3.6), 1 on a usage error.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/hostver"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/pilotb"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Fixed settings (formal-plan.md 1.4, 1.9, DR-006).
const (
	theta     = 60 * time.Second
	toolLimit = 60 * time.Second
	killGrace = 10 * time.Second
)

func main() {
	groups := flag.String("groups", "", "groups file mapping the base name of -record to T or C (scripts/pairs.sh writes it; not needed in -phase pilot-b, which runs as C)")
	typ := flag.String("type", "", "request type: a, b, or c")
	pair := flag.Uint64("pair", 0, "pair number; seeds the samples of both trials of the pair")
	phase := flag.String("phase", "", "survey, shakedown, pilot, pilot-b, calibration, or main")
	record := flag.String("record", "", "directory to record the trial in (must not exist)")
	tokenFile := flag.String("token-file", "", "file holding CLAUDE_CODE_OAUTH_TOKEN")
	harness := flag.String("harness", ".", "harness module directory")
	capsFile := flag.String("caps", "", "caps.json from cmd/caps (required for -phase main)")
	samples := flag.String("samples", "", "directory of samples drawn in advance (optional; missing samples are drawn)")
	startDir := flag.String("start-dir", "", "initial contents of the work directory (-phase pilot-b only)")
	firstStage := flag.Int("first-stage", 0, "first stage, after the stages the start has (-phase pilot-b only)")
	lastStage := flag.Int("last-stage", 0, "last stage (-phase pilot-b only)")
	limitScale := flag.Int("limit-scale", 1, "multiplies the pilot's run-time and send-back limits (-phase pilot-b only; docs/stage42-measurement-plan.md)")
	stagePlan := flag.String("stage-plan", "", "the plan of stages (stage-plan.txt of cmd/paircount; default: every stage)")
	stopFile := flag.String("stop-file", "", "the trial stops at the end of the turn once this file exists (-phase pilot-b only; docs/stage42-measurement-plan.md)")
	merge := flag.Bool("merge", false, "merge pairs of stages, 11 and 12, 13 and 14, ... (-phase pilot-b only; docs/pilot-b-plan.md 8.4)")
	runLimit := flag.Duration("run-limit", 0, "run-time limit of the trial in place of 8 hours, for accelerated fault injection only (-phase shakedown only)")
	model := flag.String("model", cost.DefaultModel, "the subject model, for the agent and its subagents (formal-plan.md 2.7, G48)")
	var agentEnv envFlags
	flag.Var(&agentEnv, "agent-env", "extra KEY=VALUE for Claude Code, for accelerated fault injection only (repeatable)")
	flag.Parse()
	group, err := groupOf(*groups, *record, *phase)
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage:", err)
		os.Exit(1)
	}
	r, err := newRun(options{group: group, typ: *typ, pair: *pair, phase: *phase, record: *record, tokenFile: *tokenFile, harness: *harness, capsFile: *capsFile,
		startDir: *startDir, firstStage: *firstStage, lastStage: *lastStage, limitScale: *limitScale, stopFile: *stopFile, stagePlan: *stagePlan, merge: *merge, runLimit: *runLimit, model: *model})
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage:", err)
		os.Exit(1)
	}
	r.agentEnv = agentEnv
	r.samples = sample.Store{Dir: *samples, Plan: r.plan}
	sum, err := r.execute()
	if werr := r.writeJSON("summary.json", r.summary(sum, err)); werr != nil && err == nil {
		err = werr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "HARNESS FAULT:", err)
		os.Exit(2)
	}
	fmt.Printf("outcome=%d stage=%d\n", sum.Outcome, sum.Stage)
}

// groupOf returns the group of the trial (DR-109, decision 2): from the
// groups file, which maps the record's base name to its group, so that the
// group is not on the command line; C in the pilot b without one, which runs
// without CLAUDE.md.
func groupOf(groups, record, phase string) (string, error) {
	if groups == "" {
		if phase == "pilot-b" {
			return "C", nil
		}
		return "", fmt.Errorf("-groups is required")
	}
	return layout.GroupOf(groups, record)
}

// instructionFiles are the files put into the work directory before the
// probe: CLAUDE.md for the T group, none for the C group. Both go through
// the same docker command (env.PutFiles), so that its command line does
// not tell the groups apart (DR-109, decision 2).
func (r *run) instructionFiles() map[string][]byte {
	if r.group == "T" {
		return map[string][]byte{"CLAUDE.md": []byte(stage.Instruction())}
	}
	return map[string][]byte{}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type run struct {
	group  string
	typ    stage.RequestType
	pair   uint64
	phase  string
	record string
	token  string
	caps   *cost.Caps // the main experiment's caps; nil in other phases
	// prev is the result of the last scoring, at prevStage.
	prev      protocol.Result
	prevStage int
	harness   string
	lastStage int
	// plan is the plan of stages the trial runs.
	plan stage.Plan
	// agentEnv holds extra environment for Claude Code; empty except in
	// accelerated fault injection.
	agentEnv []string
	// model is the subject model of the agent and its subagents, priced
	// at pricing (formal-plan.md 2.7, G48).
	model   string
	pricing cost.Model
	samples sample.Store
	// exhausted is set when the work directory passed its quota.
	exhausted bool
	// start is where a trial of the pilot b begins; nil in other phases.
	start *start
	// limitScale multiplies the pilot's limits in the pilot b (the safety
	// net of the stage-42 measurement); 0 means 1.
	limitScale int
	// stopFile stops a trial of the pilot b at the end of a turn once it
	// exists (the stop of the stage-42 measurement); empty for none.
	stopFile string
	// wakeFile ends a wait for the usage limit of a trial of the main
	// experiment once it is touched after the wait began: usage-reset
	// beside caps.json, which the user touches after using the reset of
	// the seven-day window (DR-117, decision 1; G124); empty for none.
	wakeFile string
	// merge runs the pilot b on merged pairs of stages (docs/pilot-b-plan.md
	// 8.4, pilotb.MergedScorer).
	merge bool
	// waitEnd, when not zero, is when the waits of a trial of the main
	// experiment end: a wait for the usage limit or a pause before a resend
	// that is under way then, or begins later, ends there, and the trial is
	// truncated at its stage (G129). waitCut is set once a wait has ended so.
	// A trial that is not waiting then is truncated at its stage at the end
	// of its turn (DR-120). deadlineCut is set once the trial is truncated
	// so, which the reason names (G140).
	waitEnd     time.Time
	waitCut     bool
	deadlineCut bool
	// now tells the time when the turns end; time.Now when nil.
	now func() time.Time
	// runLimitOverride, when positive, is the run-time limit of a shakedown
	// trial in place of the pilot's, so that the accelerated fault injection
	// stops a turn at its time limit (G125).
	runLimitOverride time.Duration
}

// start is the existing project a trial of the pilot b takes over
// (docs/pilot-b-plan.md): the initial contents of the work directory and the
// first stage to request.
type start struct {
	dir   string
	first int
}

// newStart checks a start: a directory without a git repository of its own
// (the trial commits it in the work directory's), and stages first..last
// with first > 1 (stage 1 starts a new project).
func newStart(dir string, first, last int) (*start, error) {
	if dir == "" {
		return nil, fmt.Errorf("-phase pilot-b needs -start-dir")
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("-start-dir %s is not a directory", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return nil, fmt.Errorf("-start-dir %s has a .git of its own", dir)
	}
	if first <= stage.FirstJSDoc || first > stage.Count || last < first || last > stage.Count {
		return nil, fmt.Errorf("-phase pilot-b needs 1 < -first-stage <= -last-stage <= %d", stage.Count)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return &start{dir: abs, first: first}, nil
}

// The work directory's quota (formal-plan.md 3.6, assumption G30): a trial
// whose work directory passes it is truncated as exhaustion by the agent's
// work, long before the disk (about 400 GB and 30 million inodes free to the
// containers) runs out. A typical work directory holds 70 MB in 1,300 files.
const (
	workQuotaKB     = 20_000_000
	workQuotaInodes = 2_000_000
)

// noteUsage records whether a disk usage measurement passed the quota.
func (r *run) noteUsage(u map[string]any) {
	kb, _ := strconv.ParseInt(fmt.Sprint(u["work_kb"]), 10, 64)
	inodes, _ := strconv.ParseInt(fmt.Sprint(u["work_inodes"]), 10, 64)
	if kb > workQuotaKB || inodes > workQuotaInodes {
		r.exhausted = true
	}
}

type envFlags []string

func (e *envFlags) String() string     { return strings.Join(*e, " ") }
func (e *envFlags) Set(v string) error { *e = append(*e, v); return nil }

// options are the command-line settings of a trial.
type options struct {
	group, typ                                  string
	pair                                        uint64
	phase, record, tokenFile, harness, capsFile string
	// startDir, firstStage, lastStage, limitScale and stopFile are for the
	// pilot b only; a limitScale of 0 means 1.
	startDir              string
	firstStage, lastStage int
	limitScale            int
	stopFile              string
	// stagePlan is the file of the plan of stages; empty for every stage.
	stagePlan string
	// merge merges pairs of stages in the pilot b (docs/pilot-b-plan.md 8.4).
	merge bool
	// runLimit is the run-time limit of a shakedown trial for accelerated
	// fault injection; zero for the pilot's.
	runLimit time.Duration
	// model is the subject model; empty for Opus 5.5 (G48).
	model string
}

func newRun(o options) (*run, error) {
	r := &run{group: o.group, pair: o.pair, phase: o.phase, record: o.record}
	switch o.group {
	case "T", "C":
	default:
		return nil, fmt.Errorf("the group must be T or C")
	}
	types := map[string]stage.RequestType{"a": stage.TypeA, "b": stage.TypeB, "c": stage.TypeC}
	t, ok := types[o.typ]
	if !ok {
		return nil, fmt.Errorf("-type must be a, b, or c")
	}
	r.typ = t
	if o.model == "" {
		o.model = cost.DefaultModel
	}
	pricing, err := cost.ModelPrices(o.model)
	if err != nil {
		return nil, fmt.Errorf("-model: %w", err)
	}
	r.model, r.pricing = o.model, pricing
	if o.limitScale == 0 {
		o.limitScale = 1
	}
	if o.phase != "pilot-b" && (o.startDir != "" || o.firstStage != 0 || o.lastStage != 0 || o.limitScale != 1 || o.stopFile != "") {
		return nil, fmt.Errorf("-start-dir, -first-stage, -last-stage, -limit-scale and -stop-file are for -phase pilot-b only")
	}
	if o.phase != "pilot-b" && o.merge {
		return nil, fmt.Errorf("-merge is for -phase pilot-b only")
	}
	if o.runLimit != 0 && o.phase != "shakedown" {
		return nil, fmt.Errorf("-run-limit is for -phase shakedown only")
	}
	r.runLimitOverride = o.runLimit
	if o.limitScale < 1 {
		return nil, fmt.Errorf("-limit-scale must be at least 1")
	}
	r.limitScale, r.stopFile = o.limitScale, o.stopFile
	plan, err := stage.LoadPlan(o.stagePlan)
	if err != nil {
		return nil, err
	}
	r.plan = plan
	switch o.phase {
	case "survey":
		// The survey of test frameworks runs stage 1 only (DR-091).
		r.lastStage = 1
	case "calibration":
		// Calibration trials run every stage of the plan without cost caps
		// (DR-092).
		r.lastStage = plan.Last()
	case "shakedown":
		r.lastStage = 3
	case "pilot":
		r.lastStage = 5
	case "pilot-b":
		// The pilot b takes over an existing project with no CLAUDE.md, as
		// the C group (docs/pilot-b-plan.md).
		if o.group != "C" {
			return nil, fmt.Errorf("-phase pilot-b runs without CLAUDE.md, as the C group")
		}
		s, err := newStart(o.startDir, o.firstStage, o.lastStage)
		if err != nil {
			return nil, err
		}
		if !plan.Contains(o.firstStage) || !plan.Contains(o.lastStage) {
			return nil, fmt.Errorf("-first-stage and -last-stage must be stages of the plan")
		}
		if o.merge {
			if err := pilotb.CheckMerge(o.firstStage, o.lastStage); err != nil {
				return nil, err
			}
		}
		r.start, r.lastStage, r.merge = s, o.lastStage, o.merge
	case "main":
		if o.capsFile == "" {
			return nil, fmt.Errorf("-phase main needs -caps")
		}
		b, err := os.ReadFile(o.capsFile)
		if err != nil {
			return nil, err
		}
		var c cost.Caps
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("caps: %w", err)
		}
		if c.Stage1.Tok <= 0 || c.Stage1.Time <= 0 {
			return nil, fmt.Errorf("caps: no stage-1 cap (Stage1); compute caps.json again with cmd/caps")
		}
		c.Plan = plan
		r.caps, r.lastStage = &c, plan.Last()
		r.wakeFile = filepath.Join(filepath.Dir(o.capsFile), "usage-reset")
		r.waitEnd = mainWaitEnd
	default:
		return nil, fmt.Errorf("-phase must be survey, shakedown, pilot, pilot-b, calibration, or main")
	}
	if o.record == "" || o.tokenFile == "" {
		return nil, fmt.Errorf("-record and -token-file are required")
	}
	if _, err := os.Stat(o.record); err == nil {
		return nil, fmt.Errorf("record directory %s exists", o.record)
	}
	tok, err := os.ReadFile(o.tokenFile)
	if err != nil {
		return nil, err
	}
	r.token = strings.TrimSpace(string(tok))
	abs, err := filepath.Abs(o.harness)
	if err != nil {
		return nil, err
	}
	r.harness = abs
	if err := os.MkdirAll(o.record, 0o755); err != nil {
		return nil, err
	}
	// The tools after the trial read the plan and the model from the record.
	if r.model != cost.DefaultModel {
		if err := os.WriteFile(r.path(cost.ModelFile), []byte(r.model+"\n"), 0o644); err != nil {
			return nil, err
		}
	}
	return r, os.WriteFile(r.path(stage.PlanFile), plan.Format(), 0o644)
}

func (r *run) path(name string) string { return filepath.Join(r.record, name) }

func (r *run) writeJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path(name), b, 0o644)
}

func (r *run) appendJSON(name string, v any) error {
	f, err := os.OpenFile(r.path(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(v)
}

func (r *run) execute() (trial.Summary, error) {
	stderr, err := os.Create(r.path("stderr.log"))
	if err != nil {
		return trial.Summary{}, err
	}
	defer stderr.Close()
	servers, err := oracle.StartAll(filepath.Join(r.harness, "oracle"), oracle.Runtime{
		Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: stderr, Timeout: 30 * time.Second,
	})
	if err != nil {
		return trial.Summary{}, fmt.Errorf("oracles: %w", err)
	}
	defer servers.Close()
	tr, err := env.Up(env.LocalDocker, readDomains(filepath.Join(r.harness, "env", "allow-domains.txt")), readDomains(filepath.Join(r.harness, "env", "proxy-domains.txt")))
	if err != nil {
		return trial.Summary{}, fmt.Errorf("environment: %w", err)
	}
	defer r.collect(tr)
	// The oracles run on the host's Node, JDK, and Ruby, which are not
	// pinned by an image: record their versions with each trial (risk audit L5).
	if err := r.writeJSON("host-versions.json", hostver.Versions()); err != nil {
		return trial.Summary{}, err
	}
	if err := r.writeJSON("containers.json", map[string]string{"net": tr.Net, "proxy": tr.Proxy, "agent": tr.Agent}); err != nil {
		return trial.Summary{}, err
	}
	if err := os.WriteFile(r.path("network.log"), []byte(tr.NetworkLog), 0o644); err != nil {
		return trial.Summary{}, err
	}
	if err := env.PutFiles(tr.Agent, r.instructionFiles()); err != nil {
		return trial.Summary{}, err
	}
	transcript, err := os.Create(r.path("transcript.jsonl"))
	if err != nil {
		return trial.Summary{}, err
	}
	defer transcript.Close()
	spec := session.Spec{
		Command: "docker", Args: r.execArgs(tr),
		Dir: r.record, Env: append(os.Environ(), "CLAUDE_CODE_OAUTH_TOKEN="+r.token, "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Pricing: r.pricing, Model: r.model, ToolLimit: toolLimit, KillGrace: killGrace, Transcript: transcript, Stderr: stderr,
		Signal: func(pgid int, sig syscall.Signal) {
			name := map[syscall.Signal]string{syscall.SIGINT: "-INT", syscall.SIGKILL: "-KILL"}[sig]
			_, _ = tr.Docker("exec", tr.Agent, "pkill", name, "-f", "claude --strict-mcp-config")
			if sig == syscall.SIGKILL {
				session.LocalSignal(pgid, sig)
			}
		},
	}
	if err := r.probe(tr); err != nil {
		return trial.Summary{}, err
	}
	// The start goes in after the probe, which compares the empty work
	// directory with the group's baseline; start.json records it instead.
	if r.start != nil {
		if err := r.seed(tr.Docker, env.CopyIn, tr.Agent); err != nil {
			return trial.Summary{}, fmt.Errorf("start: %w", err)
		}
	}
	hooks := newHookClock(tr)
	spec.Hooks = hooks.pending
	cfg := r.config(spec.RunLimited, func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
		return r.score(tr, servers.Asks(), k, scope, n)
	}, hooks.since, tr.Running, func(e trial.Entry) error {
		if err := r.appendJSON("turns.jsonl", e); err != nil {
			return err
		}
		u := r.diskUsage(tr, e.Stage)
		r.noteUsage(u)
		return r.appendJSON("usage.jsonl", u)
	})
	if r.merge {
		// docs/pilot-b-plan.md 8.4: a turn passes when stage k and then
		// stage k+1 pass; the trial goes two stages on.
		m := pilotb.NewMergedScorer(r.pairScore(func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
			return r.score(tr, servers.Asks(), k, scope, n)
		}), r.scope)
		cfg.Score = func(k int, _ protocol.Scope, _ int) (protocol.Result, error) { return m.Score(k) }
		cfg.Next = func(k int, res protocol.Result) protocol.Step { return pilotb.MergedNext(r.typ, r.lastStage, k, res) }
	}
	return cfg.Run()
}

// config is the trial's configuration: the turns, the scoring, the hooks'
// time, the check of the containers and the record of each turn come from
// the trial's environment; the limits, the waits and the deadline from the
// run.
func (r *run) config(turn trial.RunTurn, score trial.ScoreTurn, hookTime trial.HookTime, check trial.Check, log func(trial.Entry) error) trial.Config {
	first, opening := r.opening()
	return trial.Config{
		Plan: r.plan, Type: r.typ, Pricing: r.pricing,
		Turn:     turn,
		Score:    score,
		HookTime: hookTime,
		Sleep:    func(until time.Time) { r.sleep(until, time.Now, time.Sleep) },
		Pause:    func(d time.Duration) time.Duration { return r.pause(d, time.Now, time.Sleep) },
		// A turn that ended with an error is sent again only while the
		// containers run (formal-plan.md 3.6, DR-114, G89).
		Check: check,
		Truncated: func(k int, spent cost.Cost, run time.Duration, sendBacks int) bool {
			return r.truncated(k, spent, run, sendBacks)
		},
		Ended:        r.ended,
		TimeLeft:     r.timeLeft,
		TokLeft:      r.tokLeft,
		WaitBudget:   r.waitBudget(),
		FirstStage:   first,
		FirstMessage: opening,
		LastStage:    r.lastStage,
		Scope:        r.scope,
		Log:          log,
	}
}

// pairScore wraps the scoring of single stages for merged stages: a pass at
// the first stage of a pair does not replace the counterexample last sent at
// the second, so that the scoring of the second checks it again first
// (DR-096). Pairs start at the trial's first stage.
func (r *run) pairScore(score pilotb.ScoreStage) pilotb.ScoreStage {
	return func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
		prev, at := r.prev, r.prevStage
		res, err := score(k, scope, n)
		if err == nil && res.Counterexample == nil && (k-r.start.first)%2 == 0 {
			r.prev, r.prevStage = prev, at
		}
		return res, err
	}
}

func readDomains(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(strings.SplitN(line, "#", 2)[0]); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

func (r *run) score(tr *env.Trial, asks oracle.Asks, k int, scope protocol.Scope, n int) (protocol.Result, error) {
	dir := r.path(fmt.Sprintf("scoring/%02d-%03d", k, n))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return protocol.Result{}, err
	}
	if err := tr.CopyOut(env.WorkDir, filepath.Join(dir, "subject")); err != nil {
		return protocol.Result{}, err
	}
	_ = os.RemoveAll(filepath.Join(dir, "subject", ".git"))
	name := env.NewName()
	stderr, err := os.Create(filepath.Join(dir, "stderr.log"))
	if err != nil {
		return protocol.Result{}, err
	}
	defer stderr.Close()
	p, err := scorer.Start(scorer.Spec{
		Command: "docker",
		Args: append([]string{"run", "-i", "--rm", "--name", name, "--memory", scorer.ContainerMemory, "--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
			"-v", filepath.Join(dir, "subject") + ":/subject", "-v", filepath.Join(r.harness, "scorer", "server") + ":/server:ro", env.AgentImage, "node"},
			scorer.ServerArgs("/server", "/subject", env.TypeScript, theta)...),
		Kill:  func(pgid int) { _, _ = tr.Docker("kill", name); scorer.LocalKill(pgid) },
		Theta: theta, Slack: 30 * time.Second,
		Env:    append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Stderr: stderr,
	})
	if err != nil {
		return protocol.Result{}, fmt.Errorf("scoring container: %w", err)
	}
	defer p.Close()
	// Keep the subject's sources but not its dependencies, which would fill
	// the disk over a main-experiment trial (risk audit R9). This covers the
	// recheck too.
	defer os.RemoveAll(filepath.Join(dir, "subject", "node_modules"))
	// DR-096: first check whether the counterexamples sent after the previous
	// turn at this stage are fixed; send again those that are not.
	again, err := r.recheck(k, p.Call)
	if err != nil {
		return protocol.Result{}, err
	}
	if again.Counterexample != nil {
		result := again
		r.remember(k, result)
		return result, writeJSONFile(filepath.Join(dir, "score.json"), map[string]any{"recheck": true, "result": result})
	}
	key := sample.Key{Pair: r.pair, Stage: k, N: n}
	stored, err := r.samples.Get(key, scope, asks)
	if err != nil {
		return protocol.Result{}, err
	}
	result, records, err := scorer.ScoreIn(r.plan, stored.Cases, k, scope, r.counterexampleLimit(k), key.PickRand(), p.Call, asks.Judge)
	if err == nil {
		r.remember(k, result)
	}
	if werr := writeJSONFile(filepath.Join(dir, "score.json"), map[string]any{"report": stored.Report, "result": result, "records": records}); werr != nil && err == nil {
		err = werr
	}
	return result, err
}

func writeJSONFile(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// hookClock reads the hook times the snapshot hook appends in the container.
// The session reads the hooks of the turn so far from a timer's goroutine
// (pending) while the trial reads them at the end of a turn (since).
type hookClock struct {
	// read returns the contents of hook-times.tsv.
	read func() (string, error)
	// timeout bounds each read; hookReadTimeout when zero.
	timeout time.Duration
	mu      sync.Mutex
	seen    int // lines read by since; guarded by mu
}

// hookReadTimeout bounds a read of hook-times.tsv, which the session makes
// while the turn's time limit runs (G125, G135).
const hookReadTimeout = 10 * time.Second

// newHookClock reads the hook times of the trial's agent container.
func newHookClock(tr *env.Trial) *hookClock {
	return &hookClock{timeout: hookReadTimeout, read: func() (string, error) {
		return tr.Docker("exec", tr.Agent, "cat", env.HarnessDir+"/hook-times.tsv")
	}}
}

// contents reads hook-times.tsv, once more if the first read fails or
// times out (G135).
func (h *hookClock) contents() (string, error) {
	out, err := h.readWithin()
	if err != nil {
		out, err = h.readWithin()
	}
	return out, err
}

// readWithin reads hook-times.tsv, giving up after the timeout. A read
// given up on is left to end by itself (G135).
func (h *hookClock) readWithin() (string, error) {
	timeout := h.timeout
	if timeout == 0 {
		timeout = hookReadTimeout
	}
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := h.read()
		done <- result{out, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.out, r.err
	case <-timer.C:
		return "", fmt.Errorf("hook-times.tsv: no answer in %v", timeout)
	}
}

// since returns the time of the hooks appended since the last call.
func (h *hookClock) since() time.Duration {
	out, err := h.contents()
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		return 0
	}
	total, n := hooksAfter(out, h.seen)
	h.seen = n
	return total
}

// pending returns the time of the hooks appended since the last call of
// since without advancing past them: the hooks of the turn so far, by which
// the session extends the turn's time limit (G125).
func (h *hookClock) pending() time.Duration {
	out, err := h.contents()
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		return 0
	}
	total, _ := hooksAfter(out, h.seen)
	return total
}

// hooksAfter returns the time of the hooks of hook-times.tsv after its
// first seen lines, and the number of its lines. The file only grows, so it
// can be read before taking the lock.
func hooksAfter(out string, seen int) (time.Duration, int) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var total time.Duration
	for i := seen; i < len(lines); i++ {
		f := strings.Split(lines[i], "\t")
		if len(f) != 4 {
			continue
		}
		var start, end int64
		fmt.Sscan(f[2], &start)
		fmt.Sscan(f[3], &end)
		total += time.Duration(end - start)
	}
	return total, len(lines)
}

func (r *run) collect(tr *env.Trial) {
	_ = tr.CopyOut("/home/dev/.claude", r.path("claude-home"))
	_ = tr.CopyOut(env.HarnessDir, r.path("harness"))
	_ = tr.CopyOut(env.WorkDir, r.path("work"))
	if logs, err := tr.Docker("logs", tr.Proxy); err == nil {
		_ = os.WriteFile(r.path("npm-proxy.log"), []byte(logs), 0o644)
	}
	_ = tr.Down()
}

// execArgs returns the docker exec arguments that start Claude Code in the
// agent's container.
func (r *run) execArgs(tr *env.Trial) []string {
	args := []string{"exec", "-i", "-e", "CLAUDE_CODE_OAUTH_TOKEN", "-e", subagentModel(r.model)}
	for _, kv := range r.agentEnv {
		args = append(args, "-e", kv)
	}
	return append(args, tr.Agent, "claude", "--strict-mcp-config")
}

// diskUsage measures the disk and inode use of the working directory and of
// the snapshot repository after a turn (formal-plan.md 3.3).
func (r *run) diskUsage(tr *env.Trial, k int) map[string]any {
	out, err := tr.Docker("exec", tr.Agent, "sh", "-c",
		"du -sk "+env.WorkDir+" "+env.HarnessDir+" | cut -f1; find "+env.WorkDir+" | wc -l; find "+env.HarnessDir+" | wc -l")
	u := map[string]any{"stage": k, "time": time.Now().UTC()}
	if err != nil {
		u["error"] = err.Error()
		return u
	}
	f := strings.Fields(out)
	if len(f) == 4 {
		u["work_kb"], u["harness_kb"], u["work_inodes"], u["harness_inodes"] = f[0], f[1], f[2], f[3]
	}
	return u
}

// opening returns the first stage and the first message: stage 1 and its
// request, or in the pilot b the first stage of the start with the note on
// the existing project (stage.Continuation) in a new session.
func (r *run) opening() (int, string) {
	if r.start != nil && r.merge {
		return r.start.first, pilotb.MergedOpening(r.typ, r.start.first)
	}
	if r.start != nil {
		return r.start.first, stage.Continuation(r.typ, r.start.first)
	}
	return stage.FirstJSDoc, r.plan.Request(r.typ, stage.FirstJSDoc)
}

// startCommit is the message of the commit that holds the start.
const startCommit = "Initial commit"

// seed puts the start into the work directory as the agent's user and
// commits it there, as the code of an existing project, and records the
// start in start.json (docs/pilot-b-plan.md, assumptions-goal2.md G54).
func (r *run) seed(d env.Docker, copyIn func(container, src, dst string) error, agent string) error {
	files := map[string]string{}
	err := filepath.WalkDir(r.start.dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(r.start.dir, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return err
	}
	if err := copyIn(agent, r.start.dir, env.WorkDir); err != nil {
		return err
	}
	if _, err := d("exec", agent, "sh", "-c", "git -C "+env.WorkDir+" add -A && git -C "+env.WorkDir+" commit -q -m '"+startCommit+"'"); err != nil {
		return err
	}
	return r.writeJSON("start.json", map[string]any{"dir": r.start.dir, "first_stage": r.start.first, "last_stage": r.lastStage, "files": files, "commit": startCommit, "limit_scale": r.scale(), "merged": r.merge})
}

// scope picks the scored scope of stage k: stage 5 is a temporary milestone
// in the pilot (formal-plan.md 3.1), and so is the last stage in the pilot b.
func (r *run) scope(k int) protocol.Scope {
	if r.phase == "pilot" && k == 5 || r.start != nil && k == r.lastStage {
		return protocol.Milestone
	}
	return protocol.ScopeOf(k)
}

// calibrationRunLimit stops a calibration trial, which has no cost caps
// (DR-092).
const calibrationRunLimit = 72 * time.Hour

// runLimit is the run time at which a trial without cost caps stops.
func (r *run) runLimit() time.Duration {
	if r.phase == "calibration" {
		return calibrationRunLimit
	}
	if r.runLimitOverride > 0 {
		return r.runLimitOverride
	}
	return cost.PilotRunLimit * time.Duration(r.scale())
}

// sendBackLimit is the number of send-backs at a stage at which a trial
// without cost caps stops.
func (r *run) sendBackLimit() int {
	return cost.PilotSendBackLimit * r.scale()
}

// scale is the multiplier of the pilot's limits: limitScale, or 1.
func (r *run) scale() int {
	return max(r.limitScale, 1)
}

// mainWaitEnd ends the waits of the main experiment: the day, three days
// before the deadline, when the testability measurement stops starting
// anything (formal-plan.md 3.4; G112, G129).
var mainWaitEnd = time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)

// stopPoll is how often a wait for the usage limit looks for the stop file.
const stopPoll = 30 * time.Second

// sleep waits out the usage limit until a minute after it is lifted, until
// the stop file appears, so that the trial stops at the end of the turn, or
// until the wake file is touched, when the user has reset the seven-day
// window (G124). now and wait stand for the clock.
func (r *run) sleep(until time.Time, now func() time.Time, wait func(time.Duration)) {
	began := time.Now()
	r.waitUntil(r.cut(until.Add(time.Minute)), now, wait, func() bool { return r.stopped() || r.woken(began) })
	r.noteCut(now)
}

// pause waits before a turn that ended with an error is sent again
// (trial.ResendPause), or until the stop file appears or the waits end
// (G129), and returns the time it waited.
func (r *run) pause(d time.Duration, now func() time.Time, wait func(time.Duration)) time.Duration {
	start := now()
	r.waitUntil(r.cut(start.Add(d)), now, wait, r.stopped)
	r.noteCut(now)
	return now().Sub(start)
}

// cut returns the end of a wait, no later than the end of the waits.
func (r *run) cut(end time.Time) time.Time {
	if !r.waitEnd.IsZero() && end.After(r.waitEnd) {
		return r.waitEnd
	}
	return end
}

// noteCut notes, after a wait, whether the end of the waits has come, which
// truncates the trial (G129).
func (r *run) noteCut(now func() time.Time) {
	if !r.waitEnd.IsZero() && !now().Before(r.waitEnd) {
		r.waitCut = true
	}
}

// waitUntil waits until end, or until done, which it looks at every
// stopPoll when there is a stop or wake file.
func (r *run) waitUntil(end time.Time, now func() time.Time, wait func(time.Duration), done func() bool) {
	if r.stopFile == "" && r.wakeFile == "" {
		if left := end.Sub(now()); left > 0 {
			wait(left)
		}
		return
	}
	for left := end.Sub(now()); left > 0 && !done(); left = end.Sub(now()) {
		wait(min(left, stopPoll))
	}
}

// woken reports whether the wake file was touched at or after began.
func (r *run) woken(began time.Time) bool {
	if r.wakeFile == "" {
		return false
	}
	st, err := os.Stat(r.wakeFile)
	return err == nil && !st.ModTime().Before(began)
}

// stopped reports whether the stop file exists.
func (r *run) stopped() bool {
	if r.stopFile == "" {
		return false
	}
	_, err := os.Stat(r.stopFile)
	return err == nil
}

// recheck returns the counterexamples to send again (DR-096): those sent
// after the previous turn, if it was at the same stage, that are still wrong.
func (r *run) recheck(k int, call scorer.Call) (protocol.Result, error) {
	if r.prev.Counterexample == nil || r.prevStage != k {
		return protocol.Result{}, nil
	}
	return scorer.Recheck(r.prev, call)
}

// counterexampleLimit is how many counterexamples a scoring at stage k sends
// at most, the same in every phase (protocol.CounterexampleLimit).
func (r *run) counterexampleLimit(k int) int {
	return protocol.CounterexampleLimit(k)
}

// remember keeps the counterexample of a scoring for the next recheck.
func (r *run) remember(k int, result protocol.Result) {
	r.prev, r.prevStage = result, k
}

// truncated decides truncation (formal-plan.md 1.11, 3.6): the work
// directory past its quota in any phase; the caps in the main
// experiment; otherwise the run-time limit of the phase or 100 send-backs at
// the stage (DR-079, DR-092); and the stop file of the pilot b. run
// includes the turns that ended with an error and the pauses before
// resending them; in the main experiment, spent has neither, which count
// toward the wait budget instead (trial.Truncated; DR-114, addendum;
// DR-115; DR-116, decision 1). In the main experiment, it truncates every
// trial from the end of the waits on: after a wait ended there (G129), and
// at the end of a turn that was not waiting (DR-120).
func (r *run) truncated(k int, spent cost.Cost, run time.Duration, sendBacks int) bool {
	if r.exhausted || r.stopped() {
		return true
	}
	if r.waitCut || r.ended() {
		r.deadlineCut = true
		return true
	}
	if r.caps != nil {
		return r.caps.Reached(k, spent)
	}
	return run >= r.runLimit() || sendBacks >= r.sendBackLimit()
}

// ended tells whether the main experiment's trials have ended, at the end
// of the waits (DR-120), and notes that they were truncated so.
func (r *run) ended() bool {
	if r.waitEnd.IsZero() || r.clock().Before(r.waitEnd) {
		return false
	}
	r.deadlineCut = true
	return true
}

// clock returns the time now.
func (r *run) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// summary is the contents of summary.json: the trial's summary, the
// harness's error, and whether the trial was truncated by the end of the
// main experiment's trials on 2026-12-18 (DR-120, G140).
func (r *run) summary(sum trial.Summary, err error) map[string]any {
	return map[string]any{"summary": sum, "error": errString(err), "deadline": r.deadlineCut}
}

// timeLeft is how long the next turn may run: until the stage's time cap in
// the main experiment, until the phase's run-time limit otherwise.
func (r *run) timeLeft(k int, spent cost.Cost, run time.Duration) time.Duration {
	if r.caps != nil {
		return max(r.caps.TimeCap(k)-spent.Time, time.Second)
	}
	return max(r.runLimit()-run, time.Second)
}

// waitBudget is the budget of the turns that ended with an error and the
// pauses before resending them over the trial: the sum of the stages' time
// caps in the main experiment (DR-115, DR-116), none otherwise, where they
// count toward the run time.
func (r *run) waitBudget() time.Duration {
	if r.caps != nil {
		return r.caps.WaitBudget()
	}
	return 0
}

// tokLeft is the token cost the next turn may spend: up to the stage's token
// cap in the main experiment, unlimited otherwise.
func (r *run) tokLeft(k int, spent cost.Cost) float64 {
	if r.caps != nil {
		return r.caps.TokCap(k) - spent.Tok
	}
	return math.Inf(1)
}

// subagentModel is the environment that runs Claude Code's subagents on
// the subject model (G48); it overrides the container's (env.AgentEnv).
func subagentModel(m string) string { return "CLAUDE_CODE_SUBAGENT_MODEL=" + m }
