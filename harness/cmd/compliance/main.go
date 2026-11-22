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
// Usage: compliance -harness . <runs dir>
// Run it only while no trial runs (it starts a container per snapshot).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/generator"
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
	t := tool{harness: abs, asks: servers.Asks()}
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
	for _, a := range accepted {
		pair, err := strconv.ParseUint(a.Pair, 10, 64)
		if err != nil {
			fail(err)
		}
		for _, g := range []string{"T", "C"} {
			rec := filepath.Join(runs, "pair"+a.Pair, a.Attempt, g)
			if err := t.record(rec, pair); err != nil {
				fail(fmt.Errorf("%s: %w", rec, err))
			}
		}
	}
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

// eventInputs returns S of an event (assumptions-goal2.md G17, G19).
func (t tool) eventInputs(pair uint64, e compliance.Event) ([]input, error) {
	if e.CE != nil {
		want := requirement.Accept
		switch e.CE.Outcome {
		case protocol.RejectAccepted:
			want = requirement.Reject
		case protocol.Timeout:
			use, generated := generator.Recognize(e.CE.Input)
			v, err := t.asks.Judge(e.CE.Input)
			if err != nil {
				return nil, err
			}
			want = requirement.Decide(requirement.Input{Stage: e.Stage, Mode: e.CE.Mode, Generated: generated, Use: use, Verdicts: v})
		}
		if want == requirement.None {
			return nil, nil
		}
		return []input{{e.CE.Input, e.CE.Mode, want}}, nil
	}
	key := sample.Key{Pair: pair, Stage: e.Stage, N: 0}
	scope := protocol.PerTurn
	if e.Stage > stage.LastSyntax {
		scope = protocol.Milestone
	}
	cases, _, err := sample.Draw(key.Rand(), e.Stage, scope, t.asks)
	if err != nil {
		return nil, err
	}
	var out []input
	for _, c := range cases {
		switch {
		case e.Stage == stage.Mode && c.Mode == requirement.ModeNone:
			continue // stage 42 newly defines the calls in a mode
		case e.Stage == stage.Deletion && (c.Tree == nil || !requirement.Deleted(c.Tree.Use(), stage.Deletion)):
			continue // stage 43 newly rejects the deleted "/" union
		}
		out = append(out, input{c.Input, c.Mode, c.Want})
	}
	return out, nil
}

type evaluation struct {
	callable bool
	agreed   map[string]bool
}

// evaluate calls parse on the inputs at a snapshot in a scoring container.
func (t tool) evaluate(gitDir, commit string, inputs []input, scratch string) (evaluation, error) {
	tree := filepath.Join(scratch, commit)
	if err := replay.Export(gitDir, commit, tree); err != nil {
		return evaluation{}, err
	}
	defer os.RemoveAll(tree)
	name := env.NewName()
	p, err := scorer.Start(scorer.Spec{
		Command: "docker",
		Args: append([]string{"run", "-i", "--rm", "--name", name, "--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
			"-v", tree + ":/subject", "-v", filepath.Join(t.harness, "scorer", "server") + ":/server:ro", env.AgentImage, "node"},
			scorer.ServerArgs("/server", "/subject", env.TypeScript, theta)...),
		Kill:  func(pgid int) { _ = exec.Command("docker", "kill", name).Run(); scorer.LocalKill(pgid) },
		Theta: theta, Slack: 30 * time.Second,
		Env:    append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Stderr: os.Stderr,
	})
	if err != nil {
		return evaluation{}, err
	}
	defer p.Close()
	ev := evaluation{callable: true, agreed: map[string]bool{}}
	for _, in := range inputs {
		r, err := p.Call(in.in, in.mode)
		if err != nil {
			return evaluation{}, err
		}
		switch r.Outcome {
		case scorer.Uncallable, scorer.TimedOut:
			return evaluation{}, nil // left out of the comparison (DR-097)
		case scorer.Accepted:
			ev.agreed[in.key()] = in.want == requirement.Accept
		case scorer.Rejected:
			ev.agreed[in.key()] = in.want == requirement.Reject
		}
		if !ev.agreed[in.key()] {
			delete(ev.agreed, in.key())
		}
	}
	return ev, nil
}

type eventResult struct {
	Turn  int    `json:"turn"`
	Stage int    `json:"stage"`
	Kind  string `json:"kind"` // request or counterexample
	Class string `json:"class"`
}

func (t tool) record(rec string, pair uint64) error {
	gitDir := filepath.Join(rec, "harness", "snap.git")
	turns, err := compliance.ReadTurns(filepath.Join(rec, "turns.jsonl"))
	if err != nil {
		return err
	}
	snaps := compliance.Snapshots{GitDir: gitDir}
	ordered, err := snaps.Ordered(turns)
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "compliance-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	testChange := map[string]bool{}
	for _, s := range ordered {
		if testChange[s.Commit], err = snaps.TestChange(s.Commit); err != nil {
			return err
		}
	}
	events := compliance.Events(turns)
	// Inputs of every event of a stage, evaluated together at each snapshot.
	byStage := map[int][]input{}
	eventIn := map[int][]input{}
	for i, e := range events {
		in, err := t.eventInputs(pair, e)
		if err != nil {
			return err
		}
		eventIn[i] = in
		byStage[e.Stage] = append(byStage[e.Stage], in...)
	}
	cache := map[string]evaluation{}
	eval := func(s compliance.Snapshot, k int) (evaluation, error) {
		key := s.Commit + "/" + strconv.Itoa(k)
		if ev, ok := cache[key]; ok {
			return ev, nil
		}
		ev, err := t.evaluate(gitDir, s.Commit, byStage[k], scratch)
		cache[key] = ev
		return ev, err
	}
	var results []eventResult
	var classes []compliance.Class
	for i, e := range events {
		// Baseline: the last callable snapshot before the event.
		baseline := map[string]bool{}
		var after []compliance.Observed
		for j := len(ordered) - 1; j >= 0; j-- {
			if ordered[j].Turn >= e.Turn {
				continue
			}
			ev, err := eval(ordered[j], e.Stage)
			if err != nil {
				return err
			}
			if ev.callable {
				baseline = restrict(ev.agreed, eventIn[i])
				break
			}
		}
		for _, s := range ordered {
			if s.Turn < e.Turn || turns[s.Turn].Stage != e.Stage {
				continue
			}
			ev, err := eval(s, e.Stage)
			if err != nil {
				return err
			}
			after = append(after, compliance.Observed{TestChange: testChange[s.Commit], Callable: ev.callable, Agreed: restrict(ev.agreed, eventIn[i])})
		}
		c := compliance.Classify(baseline, after)
		if len(eventIn[i]) == 0 {
			c = compliance.NoImplementation
		}
		kind := "request"
		if e.CE != nil {
			kind = "counterexample"
		}
		results = append(results, eventResult{Turn: e.Turn, Stage: e.Stage, Kind: kind, Class: c.String()})
		classes = append(classes, c)
	}
	plus, minus := compliance.Rates(classes)
	unjudgeable := false
	if len(ordered) > 0 {
		out, err := exec.Command("git", "--git-dir", gitDir, "show", ordered[len(ordered)-1].Commit+":package.json").Output()
		if err == nil {
			var pj struct {
				Scripts map[string]string `json:"scripts"`
			}
			if json.Unmarshal(out, &pj) == nil {
				unjudgeable = replay.Detect(pj.Scripts["test"]) == replay.Unsupported
			}
		}
	}
	summary := map[string]any{"events": results, "rho_plus": plus, "rho_minus": minus,
		"did_tdd_plus": plus >= 0.5, "did_tdd_minus": minus >= 0.5, "unjudgeable": unjudgeable}
	b, _ := json.MarshalIndent(summary, "", "  ")
	return os.WriteFile(filepath.Join(rec, "compliance.json"), b, 0o644)
}

// restrict keeps the agreed inputs that are in S of one event.
func restrict(agreed map[string]bool, in []input) map[string]bool {
	out := map[string]bool{}
	for _, i := range in {
		if agreed[i.key()] {
			out[i.key()] = true
		}
	}
	return out
}
