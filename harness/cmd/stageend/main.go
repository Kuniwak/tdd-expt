// Command stageend measures the stage-end disagreement rate q_r(k)
// (formal-plan.md 1.6, DR-103, assumption G56) after the trials, on the
// subject copy of each completed stage (scoring/<k>-<n>/subject of the
// stage's last scoring), and splits it and the counterexamples by whether
// an input uses the element the stage added (DR-106 metric 1). q_r(k) is
// measured after the trial (A16 as DR-108 decided it). A copy that cannot
// be loaded and declares dependencies is measured again with its
// dependencies restored (Restored).
//
// For every accepted pair of a runs directory it writes, into each trial
// record, stage-end.tsv (q_r(k) by class), counterexamples.tsv (the
// counterexamples sent per stage, by class) and, for a trial that completed
// the last stage of its plan (43 unless a cut removed it), residual.tsv: the
// residual defect rate on N' = 2,000 inputs (formal-plan.md 3.7, DR-074) in
// the same columns. The samples are drawn in the plan of stages the record
// ran (its stage-plan.txt).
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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

const theta = 60 * time.Second

type tool struct {
	harness      string
	asks         oracle.Asks
	store        sample.Store
	allow, proxy []string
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
	t := tool{harness: abs, asks: servers.Asks(), store: sample.Store{Dir: *samples},
		allow: readDomains(filepath.Join(abs, "env", "allow-domains.txt")), proxy: readDomains(filepath.Join(abs, "env", "proxy-domains.txt"))}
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
		var failed [][]int
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			fail(err)
		}
		for _, rec := range recs {
			f, err := t.record(rec, pair)
			if err != nil {
				// Name the record by pair and attempt only (blinding, G42).
				fail(blind.Error(rec, err))
			}
			failed = append(failed, f)
		}
		if note := restoreNote(a.Pair, a.Attempt, failed...); note != "" {
			fmt.Fprintln(os.Stderr, note)
		}
		fmt.Fprintf(os.Stderr, "pair %s %s measured\n", a.Pair, a.Attempt)
	}
}

// restoreNote reports the stage ends of a pair whose dependencies could not
// be restored, pooling both trials and sorting the stages so that neither
// the trial nor the order the trials ran in shows (blinding, G42). The
// errors, which may name packages, stay in each record's
// stage-end-restore.txt.
func restoreNote(pair, attempt string, failed ...[]int) string {
	var all []int
	for _, f := range failed {
		all = append(all, f...)
	}
	if len(all) == 0 {
		return ""
	}
	sort.Ints(all)
	stages := make([]string, len(all))
	for i, k := range all {
		stages[i] = strconv.Itoa(k)
	}
	return fmt.Sprintf("pair %s %s: restoring the dependencies failed at %d stage ends (stages %s; details in stage-end-restore.txt of each record)",
		pair, attempt, len(all), strings.Join(stages, " "))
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

// record measures one trial record and returns the stages whose
// dependencies could not be restored; their errors go to the record's
// stage-end-restore.txt.
func (t tool) record(rec string, pair uint64) ([]int, error) {
	failed, err := t.measureRecord(rec, pair)
	if len(failed) > 0 {
		var b strings.Builder
		for _, f := range failed {
			fmt.Fprintf(&b, "%s\t%s\n", f.what, strings.ReplaceAll(f.detail, "\n", " "))
		}
		if werr := os.WriteFile(filepath.Join(rec, "stage-end-restore.txt"), []byte(b.String()), 0o644); werr != nil && err == nil {
			err = werr
		}
	}
	var stages []int
	for _, f := range failed {
		stages = append(stages, f.stage)
	}
	return stages, err
}

// restoreFailure is a stage end whose dependencies could not be restored.
type restoreFailure struct {
	stage        int
	what, detail string
}

func (t tool) measureRecord(rec string, pair uint64) ([]restoreFailure, error) {
	var failed []restoreFailure
	// The samples are drawn in the plan of stages the trial ran (its
	// stage-plan.txt; the full plan for a record without one).
	plan, err := stage.RecordPlan(rec)
	if err != nil {
		return nil, err
	}
	t.store.Plan = plan
	sent, err := stageend.Counterexamples(rec)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(rec, "counterexamples.tsv"), []byte(stageend.FormatCounts(stageend.CountCounterexamples(sent))), 0o644); err != nil {
		return nil, err
	}
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "stageend-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	var rows []stageend.Row
	for i, k := range stages {
		cases, err := t.cases(pair, k)
		if err != nil {
			return failed, err
		}
		row, warn, err := t.measure(dirs[i], filepath.Join(scratch, strconv.Itoa(k)), k, cases)
		if err != nil {
			return failed, fmt.Errorf("stage %d: %w", k, err)
		}
		if warn != "" {
			failed = append(failed, restoreFailure{stage: k, what: "stage " + strconv.Itoa(k), detail: warn})
		}
		rows = append(rows, row)
	}
	if err := os.WriteFile(filepath.Join(rec, "stage-end.tsv"), []byte(stageend.FormatRows(rows)), 0o644); err != nil {
		return failed, err
	}
	// The residual defect rate, for a trial that completed the plan's last
	// stage (43 unless the cut removed it).
	if len(stages) == 0 || stages[len(stages)-1] != plan.Last() {
		return failed, nil
	}
	cases, err := t.residualCases(pair)
	if err != nil {
		return failed, err
	}
	row, warn, err := t.measure(dirs[len(dirs)-1], filepath.Join(scratch, "residual"), plan.Last(), cases)
	if err != nil {
		return failed, fmt.Errorf("residual: %w", err)
	}
	if warn != "" {
		failed = append(failed, restoreFailure{stage: plan.Last(), what: "residual", detail: warn})
	}
	return failed, os.WriteFile(filepath.Join(rec, "residual.tsv"), []byte(stageend.FormatRows([]stageend.Row{row})), 0o644)
}

// residualCases returns the residual sample of the pair (DR-074): N' =
// 2,000 inputs of the milestone scope of the last stage of the store's plan,
// drawn once and kept.
func (t tool) residualCases(pair uint64) ([]sample.Case, error) {
	key := stageend.ResidualKey(pair)
	st, ok, err := t.store.Load(key)
	if err != nil {
		return nil, err
	}
	if ok && st.Scope == protocol.Milestone && len(st.Cases) == stageend.ResidualSize.Valid+stageend.ResidualSize.Invalid {
		return st.Cases, nil
	}
	cases, rep, err := sample.DrawSizedIn(t.store.Plan, stageend.ResidualRand(pair), t.store.Plan.Last(), protocol.Milestone, stageend.ResidualSize, t.asks)
	if err != nil {
		return nil, err
	}
	return cases, t.store.Save(key, sample.Stored{Generator: generator.Version, Scope: protocol.Milestone, Cases: cases, Report: rep})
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
	cases, rep, err := sample.DrawIn(t.store.Plan, stageend.Rand(pair, k), k, protocol.Milestone, t.asks)
	if err != nil {
		return nil, err
	}
	return cases, t.store.Save(key, sample.Stored{Generator: generator.Version, Scope: protocol.Milestone, Cases: cases, Report: rep})
}

// measure calls parse on the cases at a stage-end copy in a scoring
// container like the trial's (no network, 1 GB). The copy goes to scratch
// first so that nothing the subject writes reaches the record. The copy has
// no node_modules (runtrial removes them): when it cannot be loaded and
// declares dependencies, they are restored (restore) and the copy is
// measured again. A copy that still cannot be loaded has q_r(k) missing.
// warn is the error of a restore that failed, which the caller keeps out of
// the terminal (blinding, G42).
func (t tool) measure(subject, scratch string, k int, cases []sample.Case) (row stageend.Row, warn string, err error) {
	if err := scorer.CopySubject(subject, scratch); err != nil {
		return stageend.Row{}, "", err
	}
	row, err = t.score(scratch, k, cases)
	if err != nil || !row.LoadError || !stageend.DeclaresDependencies(scratch) {
		return row, "", err
	}
	if err := t.restore(scratch); err != nil {
		// The install failed (a denied package, A12, or one the registry no
		// longer has): the copy stays unloadable and q_r(k) missing.
		return row, err.Error(), nil
	}
	row, err = t.score(scratch, k, cases)
	row.Restored = true
	return row, "", err
}

// restore installs the dependencies of the copy in scratch as the trial
// could have: in a trial environment whose npm reaches the registry only
// through the harness's proxy and its deny list (A12), with npm ci from the
// lockfile when there is one (the versions of the trial) and npm install
// otherwise. Install scripts are not run, as in replay.Load.
func (t tool) restore(scratch string) error {
	tr, err := env.Up(env.LocalDocker, t.allow, t.proxy)
	if err != nil {
		return err
	}
	defer tr.Down()
	const dir = "/home/dev/restore"
	if err := env.CopyIn(tr.Agent, scratch, dir); err != nil {
		return err
	}
	install := "cd " + dir + " && if [ -f package-lock.json ]; then npm ci --ignore-scripts --no-audit --no-fund; else npm install --ignore-scripts --no-audit --no-fund; fi"
	if out, err := tr.Docker("exec", tr.Agent, "sh", "-c", install); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return tr.CopyOut(dir+"/node_modules", filepath.Join(scratch, "node_modules"))
}

// score runs the cases against the copy in scratch.
func (t tool) score(scratch string, k int, cases []sample.Case) (stageend.Row, error) {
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
