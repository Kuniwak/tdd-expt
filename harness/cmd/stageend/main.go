// Command stageend measures the stage-end disagreement rate q_r(k)
// (formal-plan.md 1.6, DR-103, assumption G56) after the trials, on the
// subject copy of each completed stage (scoring/<k>-<n>/subject of the
// stage's last scoring), and splits it and the counterexamples by whether
// an input uses the element the stage added (DR-106 metric 1). Measuring
// after the trial is provisional until the owner decides (assumption G64).
//
// For every accepted pair of a runs directory it writes, into each trial
// record, stage-end.tsv (q_r(k) by class) and counterexamples.tsv (the
// counterexamples sent per stage, by class).
//
// Usage: stageend -harness . -samples <dir> <runs dir>
// The samples of q_r(k) are kept in -samples, drawn when missing. Run it
// only while no trial runs (it starts a scoring container per stage end).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

const theta = 60 * time.Second

type tool struct {
	harness string
	asks    oracle.Asks
	store   sample.Store
}

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	samples := flag.String("samples", "", "directory keeping the samples of q_r(k)")
	flag.Parse()
	if flag.NArg() != 1 || *samples == "" {
		fail(fmt.Errorf("usage: stageend -harness <dir> -samples <dir> <runs dir>"))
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
	t := tool{harness: abs, asks: servers.Asks(), store: sample.Store{Dir: *samples}}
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
				// Name the record by pair and attempt only (blinding, G42).
				fail(fmt.Errorf("pair %s %s: %s", a.Pair, a.Attempt, strings.ReplaceAll(err.Error(), rec, "<record>")))
			}
		}
		fmt.Fprintf(os.Stderr, "pair %s %s measured\n", a.Pair, a.Attempt)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

func (t tool) record(rec string, pair uint64) error {
	sent, err := stageend.Counterexamples(rec)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(rec, "counterexamples.tsv"), []byte(stageend.FormatCounts(stageend.CountCounterexamples(sent))), 0o644); err != nil {
		return err
	}
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "stageend-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	var rows []stageend.Row
	for i, k := range stages {
		cases, err := t.cases(pair, k)
		if err != nil {
			return err
		}
		row, err := t.measure(dirs[i], filepath.Join(scratch, strconv.Itoa(k)), k, cases)
		if err != nil {
			return fmt.Errorf("stage %d: %w", k, err)
		}
		rows = append(rows, row)
	}
	return os.WriteFile(filepath.Join(rec, "stage-end.tsv"), []byte(stageend.FormatRows(rows)), 0o644)
}

// cases returns the sample of q_r(k) of the pair: 400 inputs of the
// milestone scope (assumption G56), drawn once and kept.
func (t tool) cases(pair uint64, k int) ([]sample.Case, error) {
	key := stageend.Key(pair, k)
	st, ok, err := t.store.Load(key)
	if err != nil {
		return nil, err
	}
	if ok && st.Scope == protocol.Milestone {
		return st.Cases, nil
	}
	cases, rep, err := sample.Draw(stageend.Rand(pair, k), k, protocol.Milestone, t.asks)
	if err != nil {
		return nil, err
	}
	return cases, t.store.Save(key, sample.Stored{Generator: generator.Version, Scope: protocol.Milestone, Cases: cases, Report: rep})
}

// measure calls parse on the cases at a stage-end copy in a scoring
// container like the trial's (no network, 1 GB). The copy goes to scratch
// first so that nothing the subject writes reaches the record. The copy has
// no node_modules (runtrial removes them), so a subject that needs a
// dependency at run time cannot be loaded: its q_r(k) is missing.
func (t tool) measure(subject, scratch string, k int, cases []sample.Case) (stageend.Row, error) {
	if err := scorer.CopySubject(subject, scratch); err != nil {
		return stageend.Row{}, err
	}
	name := env.NewName()
	p, err := scorer.Start(scorer.Spec{
		Command: "docker",
		Args: append([]string{"run", "-i", "--rm", "--name", name, "--memory", scorer.ContainerMemory, "--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
			"-v", scratch + ":/subject", "-v", filepath.Join(t.harness, "scorer", "server") + ":/server:ro", env.AgentImage, "node"},
			scorer.ServerArgs("/server", "/subject", env.TypeScript, theta)...),
		Kill: func(pgid int) { _ = exec.Command("docker", "kill", name).Run(); scorer.LocalKill(pgid) },
		// A call after a timeout first loads the module again (cmd/compliance).
		Theta: theta, Slack: theta + 30*time.Second,
		Env:    append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Stderr: os.Stderr,
	})
	if err != nil {
		return stageend.Row{}, err
	}
	defer p.Close()
	if p.Uncallable != "" {
		return stageend.Row{Stage: k, LoadError: true}, nil
	}
	tally, err := stageend.Measure(cases, k, p.Call)
	return stageend.Row{Stage: k, Tally: tally}, err
}
