// Command compliance judges test-first per harness event (formal-plan.md
// 1.12, DR-097 to DR-100) for every accepted pair of a runs directory and
// writes compliance.json into each trial record.
//
// For each event it fixes the inputs S (assumptions-goal2.md G17, G19),
// calls parse on S at the snapshots of the event's stage in a scoring
// container, and classifies the event by the first snapshot that agrees on
// an input never agreed on before (the implementation point) and the test
// changes before it.
//
// It writes the fields cmd/delta reads (rho, did_tdd, unjudgeable) to
// compliance.json first, then, into compliance-secondary.json, the
// secondary results of DR-106 metrics 4 to 7 (assumption G63), which do not
// enter rho, phi, or the decision. A failure of the secondary results keeps
// compliance.json, writes the error without the record's path into
// compliance-secondary.json, and is reported per pair without the group
// (assumption G73). The secondary results are the split
// of not-test-first into test-last and no test, the kinds per stage and
// around the first automatic compaction, the edits between verification
// runs (tests or check scripts), and the share of body edits that keep
// parse's behavior on fixed inputs and change no test. Of the breakdown of
// formal-plan.md 2.6 it also writes the rates of the request events and of
// the counterexample events apart, the test runs that ran every test, and
// the commits of the window of every test-first event, in which cmd/replay
// looks for a failing test (assumption G87).
//
// Usage: compliance -harness . <runs dir>
// Run it only while no trial runs (it starts a container per snapshot).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

const theta = 60 * time.Second

type tool struct {
	harness string
	asks    oracle.Asks
	// calls and timeouts count the calls of parse and the timed-out ones,
	// pooled over both groups, for the progress lines (assumption G43).
	calls, timeouts *atomic.Int64
	// plan is the plan of stages of the record being judged (its
	// stage-plan.txt); the zero value is stage.Full.
	plan stage.Plan
}

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	flag.Parse()
	if flag.NArg() != 1 {
		fail(fmt.Errorf("usage: compliance -harness <dir> <runs dir>"))
	}
	abs, err := filepath.Abs(*harness)
	if err != nil {
		fail(err)
	}
	servers, err := oracle.StartAll(filepath.Join(abs, "oracle"), oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		fail(err)
	}
	defer servers.Close()
	t := tool{harness: abs, asks: servers.Asks(), calls: new(atomic.Int64), timeouts: new(atomic.Int64)}
	began := time.Now()
	runs := flag.Arg(0)
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		fail(err)
	}
	accepted, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		fail(err)
	}
	secondaryFailed := 0
	for _, a := range accepted {
		pair, err := strconv.ParseUint(a.Pair, 10, 64)
		if err != nil {
			fail(err)
		}
		var recs []string
		secErrs := map[string]error{}
		dirs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			fail(err)
		}
		for _, rec := range dirs {
			secErr, err := t.record(rec, pair)
			if err != nil {
				fail(withoutGroup(err, rec))
			}
			recs, secErrs[rec] = append(recs, rec), secErr
		}
		// After both trials, so that the time of the line does not show
		// which trial failed (G42).
		for _, n := range secondaryNotes(recs, secErrs) {
			fmt.Fprintln(os.Stderr, n)
			secondaryFailed++
		}
		// Progress without group labels: both trials of the pair are done.
		fmt.Fprintf(os.Stderr, "pair %s %s judged; %d calls, %d timed out, %v elapsed\n",
			a.Pair, a.Attempt, t.calls.Load(), t.timeouts.Load(), time.Since(began).Round(time.Second))
	}
	if secondaryFailed > 0 {
		fmt.Fprintf(os.Stderr, "%d records without secondary results; compliance.json, which cmd/delta reads, is written for every record\n", secondaryFailed)
	}
}

// withoutGroup names the failed record by its pair and attempt only, so the
// message does not tell which group failed (blinding, assumption G42); the
// record's path is taken out as written, cleaned, and absolute (blind).
func withoutGroup(err error, rec string) error {
	return blind.Error(rec, err)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

type input struct {
	in   string
	mode requirement.Mode
	want requirement.Requirement
}

func (i input) key() string { return fmt.Sprintf("%d\x00%s", i.mode, i.in) }

// eventInputs returns S of an event (assumptions-goal2.md G17, G19): for a
// counterexample event, the inputs of every counterexample it sent (G60).
func (t tool) eventInputs(pair uint64, e compliance.Event) ([]input, error) {
	if len(e.CEs) > 0 {
		var out []input
		for _, ce := range e.CEs {
			want, err := t.counterexampleWant(e.Stage, ce)
			if err != nil {
				return nil, err
			}
			if want == requirement.None {
				continue
			}
			out = append(out, input{ce.Input, ce.Mode, want})
		}
		return out, nil
	}
	key := sample.Key{Pair: pair, Stage: e.Stage, N: 0}
	scope := protocol.PerTurn
	if e.Stage > stage.LastSyntax {
		scope = protocol.Milestone
	}
	cases, _, err := sample.DrawIn(t.plan, key.Rand(), e.Stage, scope, t.asks)
	if err != nil {
		return nil, err
	}
	return requestInputs(e.Stage, cases), nil
}

// counterexampleWant returns the requirement on the input of a
// counterexample: the opposite of the wrong answer, or, after a timeout, what
// the requirement of the stage decides (None leaves the input out of S,
// assumption G19).
func (t tool) counterexampleWant(k int, ce protocol.Counterexample) (requirement.Requirement, error) {
	switch ce.Outcome {
	case protocol.RejectAccepted:
		return requirement.Reject, nil
	case protocol.Timeout:
		use, generated := generator.Recognize(ce.Input)
		v, err := t.asks.Judge(ce.Input)
		if err != nil {
			return requirement.None, err
		}
		return requirement.Decide(requirement.Input{Plan: t.plan, Stage: k, Mode: ce.Mode, Generated: generated, Use: use, Verdicts: v}), nil
	}
	return requirement.Accept, nil
}

// requestInputs returns S of the request of stage k from the stage's sample
// (assumption G17). At stage 1, whose baseline is empty, it keeps only the
// inputs to accept when there are any: a placeholder that throws on every
// input must not make an implementation point by agreeing on the inputs to
// reject (assumption G31).
func requestInputs(k int, cases []sample.Case) []input {
	var out, accept []input
	for _, c := range cases {
		switch {
		case k == stage.Mode && c.Mode == requirement.ModeNone:
			continue // stage 42 newly defines the calls in a mode
		case k == stage.Deletion && (c.Tree == nil || !requirement.Deleted(c.Tree.Use(), stage.Deletion)):
			continue // stage 43 newly rejects the deleted "/" union
		}
		out = append(out, input{c.Input, c.Mode, c.Want})
		if c.Want == requirement.Accept {
			accept = append(accept, input{c.Input, c.Mode, c.Want})
		}
	}
	if k == 1 && len(accept) > 0 {
		return accept
	}
	return out
}

// parallel is the number of scoring containers that evaluate the inputs of
// one snapshot at a time; each call that times out takes theta
// (assumption G43).
const parallel = 4

// evaluate calls parse on the inputs at a snapshot, split over parallel
// scoring containers.
func (t tool) evaluate(gitDir, commit string, inputs []input, scratch string) (compliance.Evaluation, error) {
	chunks := splitInputs(inputs, parallel)
	evs := make([]compliance.Evaluation, len(chunks))
	errs := make([]error, len(chunks))
	var wg sync.WaitGroup
	for i, c := range chunks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			evs[i], errs[i] = t.evaluateChunk(gitDir, commit, c, filepath.Join(scratch, strconv.Itoa(i)))
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return compliance.Evaluation{}, err
	}
	if len(chunks) == 0 {
		return compliance.Evaluation{Callable: true, Agreed: map[string]bool{}}, nil
	}
	return mergeEvaluations(evs), nil
}

// splitInputs deals the inputs to at most n non-empty chunks.
func splitInputs(inputs []input, n int) [][]input {
	chunks := make([][]input, min(n, len(inputs)))
	for i, in := range inputs {
		chunks[i%len(chunks)] = append(chunks[i%len(chunks)], in)
	}
	return chunks
}

// mergeEvaluations joins the agreements of the chunks of one snapshot; the
// snapshot is left out when a chunk could not load the module.
func mergeEvaluations(evs []compliance.Evaluation) compliance.Evaluation {
	out := compliance.Evaluation{Callable: true, Agreed: map[string]bool{}}
	for _, ev := range evs {
		if !ev.Callable {
			return compliance.Evaluation{}
		}
		for k := range ev.Agreed {
			out.Agreed[k] = true
		}
	}
	return out
}

// evaluateChunk calls parse on the inputs at a snapshot in a scoring container.
func (t tool) evaluateChunk(gitDir, commit string, inputs []input, scratch string) (compliance.Evaluation, error) {
	tree := filepath.Join(scratch, commit)
	if err := replay.Export(gitDir, commit, tree); err != nil {
		return compliance.Evaluation{}, err
	}
	defer os.RemoveAll(tree)
	name := env.NewName()
	p, err := scorer.Start(scorer.Spec{
		Command: "docker",
		Args: append([]string{"run", "-i", "--rm", "--name", name, "--memory", scorer.ContainerMemory, "--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
			"-v", tree + ":/subject", "-v", filepath.Join(t.harness, "scorer", "server") + ":/server:ro", env.AgentImage, "node"},
			scorer.ServerArgs("/server", "/subject", env.TypeScript, theta)...),
		Kill: func(pgid int) { _ = exec.Command("docker", "kill", name).Run(); scorer.LocalKill(pgid) },
		// A call after a timeout first loads the module again, so the
		// server may take up to two time limits for one answer.
		Theta: theta, Slack: theta + 30*time.Second,
		Env:    append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Stderr: os.Stderr,
	})
	if err != nil {
		return compliance.Evaluation{}, err
	}
	defer p.Close()
	call := func(in string, m requirement.Mode) (scorer.Result, error) {
		r, err := p.Call(in, m)
		t.calls.Add(1)
		if r.Outcome == scorer.TimedOut {
			t.timeouts.Add(1)
		}
		return r, err
	}
	return agreement(p.Uncallable, call, inputs)
}

// agreement calls parse on each input and keeps the inputs on which it agreed
// with the requirement. loadError is the reason the module could not be
// loaded, or "".
func agreement(loadError string, call func(string, requirement.Mode) (scorer.Result, error), inputs []input) (compliance.Evaluation, error) {
	if loadError != "" {
		return compliance.Evaluation{}, nil // left out of the comparison (DR-097)
	}
	ev := compliance.Evaluation{Callable: true, Agreed: map[string]bool{}}
	for _, in := range inputs {
		r, err := call(in.in, in.mode)
		if err != nil {
			return compliance.Evaluation{}, err
		}
		// A call that times out or ends the worker does not agree; the
		// server restarts the worker for the next input (assumption G39).
		switch r.Outcome {
		case scorer.Accepted:
			ev.Agreed[in.key()] = in.want == requirement.Accept
		case scorer.Rejected:
			ev.Agreed[in.key()] = in.want == requirement.Reject
		}
		if !ev.Agreed[in.key()] {
			delete(ev.Agreed, in.key())
		}
	}
	return ev, nil
}

type eventResult struct {
	Turn  int    `json:"turn"`
	Stage int    `json:"stage"`
	Kind  string `json:"kind"` // request or counterexample
	Class string `json:"class"`
	// AfterPoint splits not-test-first into "test-last" and "no-test"
	// (DR-106 metric 4); empty for the other classes.
	AfterPoint string `json:"after_point,omitempty"`
}

// fixedInputs returns R_k of DR-106 metric 7 (assumption G63): S of every
// event of stage k and the milestone-range sample of stage k drawn with the
// seed of the pair, the stage, and scoring count 0, without the inputs whose
// requirement is none.
func (t tool) fixedInputs(pair uint64, k int, events []input) ([]input, error) {
	cases, _, err := sample.DrawIn(t.plan, sample.Key{Pair: pair, Stage: k, N: 0}.Rand(), k, protocol.Milestone, t.asks)
	if err != nil {
		return nil, err
	}
	var sampled []input
	for _, c := range cases {
		if c.Want != requirement.None {
			sampled = append(sampled, input{c.Input, c.Mode, c.Want})
		}
	}
	return unionInputs(events, sampled), nil
}

// secondary measures DR-106 metrics 6 and 7 of a record (assumption G63).
func (t tool) secondary(rec, gitDir, scratch string, pair uint64, turns []compliance.Turn, ordered []compliance.Snapshot, byStage map[int][]input, testChange map[string]bool) (granularity, refactoring, error) {
	snaps := compliance.Snapshots{GitDir: gitDir}
	calls, err := compliance.ReadTranscript(filepath.Join(rec, "transcript.jsonl"))
	if err != nil {
		return granularity{}, refactoring{}, err
	}
	commits, err := snaps.Commits()
	if err != nil {
		return granularity{}, refactoring{}, err
	}
	codeEdit, bodyEdit := map[string]bool{}, map[string]bool{}
	for _, s := range ordered {
		if codeEdit[s.Commit], bodyEdit[s.Commit], err = snaps.Edits(s.Commit); err != nil {
			return granularity{}, refactoring{}, err
		}
	}
	steps := compliance.StepsOf(calls, commits, codeEdit, func(rev string) compliance.Files {
		return func(p string) (string, bool) { return snaps.File(rev, p) }
	})
	fixed := map[int][]input{}
	cache := map[string]compliance.Evaluation{}
	evalFixed := func(s compliance.Snapshot, k int) (compliance.Evaluation, error) {
		if _, ok := fixed[k]; !ok {
			in, err := t.fixedInputs(pair, k, byStage[k])
			if err != nil {
				return compliance.Evaluation{}, err
			}
			fixed[k] = in
		}
		// Snapshots with the same tree behave the same (calls without a
		// file change): evaluate each tree once per stage.
		tree, err := exec.Command("git", "--git-dir", gitDir, "rev-parse", s.Commit+"^{tree}").Output()
		if err != nil {
			return compliance.Evaluation{}, err
		}
		key := strings.TrimSpace(string(tree)) + "/" + strconv.Itoa(k)
		if ev, ok := cache[key]; ok {
			return ev, nil
		}
		ev, err := t.evaluate(gitDir, s.Commit, fixed[k], scratch)
		cache[key] = ev
		return ev, err
	}
	total, stages, err := compliance.Refactor(turns, ordered, bodyEdit, testChange, evalFixed)
	if err != nil {
		return granularity{}, refactoring{}, err
	}
	return granularityResult(compliance.Granulate(steps)), refactoringResult(total, stages), nil
}

// record judges a record and writes its results; secErr is a failure of
// the secondary results only (writeResults).
func (t tool) record(rec string, pair uint64) (secErr, err error) {
	if t.plan, err = stage.RecordPlan(rec); err != nil {
		return nil, err
	}
	gitDir := filepath.Join(rec, "harness", "snap.git")
	turns, err := compliance.ReadTurns(filepath.Join(rec, "turns.jsonl"))
	if err != nil {
		return nil, err
	}
	snaps := compliance.Snapshots{GitDir: gitDir}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "compliance-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	testChange := map[string]bool{}
	for _, s := range ordered {
		if testChange[s.Commit], err = snaps.TestChange(s.Commit); err != nil {
			return nil, err
		}
	}
	events := compliance.Events(turns)
	// Inputs of every event of a stage, evaluated together at each snapshot.
	byStage := map[int][]input{}
	eventIn := map[int][]input{}
	for i, e := range events {
		in, err := t.eventInputs(pair, e)
		if err != nil {
			return nil, err
		}
		eventIn[i] = in
		byStage[e.Stage] = append(byStage[e.Stage], in...)
	}
	cache := map[string]compliance.Evaluation{}
	eval := func(s compliance.Snapshot, k int) (compliance.Evaluation, error) {
		key := s.Commit + "/" + strconv.Itoa(k)
		if ev, ok := cache[key]; ok {
			return ev, nil
		}
		ev, err := t.evaluate(gitDir, s.Commit, byStage[k], scratch)
		cache[key] = ev
		return ev, err
	}
	keys := make([][]string, len(events))
	for i := range events {
		for _, in := range eventIn[i] {
			keys[i] = append(keys[i], in.key())
		}
	}
	judgments, err := compliance.Judge(turns, ordered, events, keys, testChange, eval)
	if err != nil {
		return nil, err
	}
	classes := make([]compliance.Class, len(judgments))
	for i, j := range judgments {
		classes[i] = j.Class
	}
	var results []eventResult
	for i, e := range events {
		kind := "request"
		if len(e.CEs) > 0 {
			kind = "counterexample"
		}
		results = append(results, eventResult{Turn: e.Turn, Stage: e.Stage, Kind: kind, Class: classes[i].String(), AfterPoint: afterPoint(judgments[i])})
	}
	plus, minus := compliance.Rates(classes)
	unjudgeable := false
	if len(ordered) > 0 {
		out, err := exec.Command("git", "--git-dir", gitDir, "show", ordered[len(ordered)-1].Commit+":package.json").Output()
		if err == nil {
			unjudgeable = compliance.Unjudgeable(out)
		}
	}
	decision := map[string]any{"events": results, "rho_plus": plus, "rho_minus": minus,
		"did_tdd_plus": plus >= 0.5, "did_tdd_minus": minus >= 0.5, "unjudgeable": unjudgeable}
	return writeResults(rec, decision, func() (map[string]any, error) {
		return t.secondaryResults(rec, gitDir, scratch, pair, turns, ordered, byStage, testChange, events, judgments)
	})
}

// writeResults writes the fields cmd/delta reads to compliance.json first,
// then the secondary results to compliance-secondary.json. A failure of the
// secondary results leaves compliance.json in place: it is returned as
// secErr and written to compliance-secondary.json as {"error": ...}, with
// the record's path taken out (blinding, G42). err is a failure to write
// compliance.json.
func writeResults(rec string, decision map[string]any, secondary func() (map[string]any, error)) (secErr, err error) {
	out, _ := json.MarshalIndent(decision, "", "  ")
	if err := os.WriteFile(filepath.Join(rec, "compliance.json"), out, 0o644); err != nil {
		return nil, err
	}
	sec, secErr := secondary()
	if secErr != nil {
		secErr = errors.New(blind.Scrub(secErr.Error(), rec))
		sec = map[string]any{"error": secErr.Error()}
	}
	out, _ = json.MarshalIndent(sec, "", "  ")
	if err := os.WriteFile(filepath.Join(rec, "compliance-secondary.json"), out, 0o644); err != nil {
		return secErr, err
	}
	return secErr, nil
}

// secondaryNotes returns a line per record of a pair whose secondary
// results failed, named by pair and attempt only and sorted, so that
// neither the group nor the order the trials ran in shows (G42).
func secondaryNotes(recs []string, errs map[string]error) []string {
	var out []string
	for _, rec := range recs {
		if err := errs[rec]; err != nil {
			out = append(out, "secondary results failed (the decision is kept): "+blind.Error(rec, err).Error())
		}
	}
	sort.Strings(out)
	return out
}

// secondaryResults returns the secondary results of DR-106 metrics 4 to 7
// (assumption G63); they do not enter rho, phi, or the decision.
func (t tool) secondaryResults(rec, gitDir, scratch string, pair uint64, turns []compliance.Turn, ordered []compliance.Snapshot, byStage map[int][]input, testChange map[string]bool, events []compliance.Event, judgments []compliance.Judgment) (map[string]any, error) {
	compactions, inits, err := compliance.Compactions(filepath.Join(rec, "transcript.jsonl"))
	if err != nil {
		return nil, err
	}
	b := breakdown(events, judgments, compactions, inits, len(turns))
	gran, ref, err := t.secondary(rec, gitDir, scratch, pair, turns, ordered, byStage, testChange)
	if err != nil {
		return nil, err
	}
	return map[string]any{"kinds": b.Kinds, "by_stage": b.ByStage, "by_kind": b.ByKind, "compaction": b.Compaction, "granularity": gran, "refactoring": ref,
		"test_first_windows": testFirstWindows(turns, ordered, events, judgments)}, nil
}
