// Command replay re-runs the tests at every snapshot of trial records and
// writes the observations, for the secondary compliance results (red runs;
// DR-090). The test-first rate comes from cmd/compliance (DR-097). When
// cmd/compliance has written the windows of the test-first events
// (compliance-secondary.json), replay-summary.json also counts the windows
// in which a test failed (formal-plan.md 2.6, assumption G87); run
// cmd/compliance first.
// Usage: replay -harness <dir> <record dir>...
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/replay"
)

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	flag.Parse()
	if err := run(*harness, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// run replays each record in turn and stops at the first error.
func run(harness string, recs []string) error {
	for _, rec := range recs {
		if err := replayRecord(harness, rec); err != nil {
			return blind.Error(rec, err) // blinding, G42
		}
	}
	return nil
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

func replayRecord(harness, rec string) error {
	gitDir := filepath.Join(rec, "harness", "snap.git")
	log, err := exec.Command("git", "--git-dir", gitDir, "log", "--reverse", "--format=%H %s").Output()
	if err != nil {
		return err
	}
	tr, err := env.Up(env.LocalDocker, readDomains(filepath.Join(harness, "env", "allow-domains.txt")), readDomains(filepath.Join(harness, "env", "proxy-domains.txt")))
	if err != nil {
		return err
	}
	defer tr.Down()
	r := replay.Runner{Trial: tr, ReportersDir: filepath.Join(harness, "replay", "reporters"), Timeout: 120 * time.Second}
	if err := r.Prepare(); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "replay-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var obs []replay.Observation
	var last replay.Observation
	for i, line := range strings.Split(strings.TrimSpace(string(log)), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		commit, tool := f[0], f[1]
		changed, err := exec.Command("git", "--git-dir", gitDir, "diff-tree", "--root", "--no-commit-id", "--name-only", "-r", commit).Output()
		if err != nil {
			return err
		}
		paths := strings.Fields(string(changed))
		var o replay.Observation
		if len(paths) == 0 && i > 0 {
			o = last // nothing changed: the tests behave as before
		} else {
			tree := filepath.Join(tmp, fmt.Sprint(i))
			if err := replay.Export(gitDir, commit, tree); err != nil {
				return err
			}
			if o, err = r.Observe(tree); err != nil {
				return err
			}
			_ = os.RemoveAll(tree)
		}
		o.Commit, o.Tool, o.Changed = commit, tool, paths
		obs = append(obs, o)
		last = o
	}
	out, err := os.Create(filepath.Join(rec, "replay.jsonl"))
	if err != nil {
		return err
	}
	defer out.Close()
	enc := json.NewEncoder(out)
	unsupported, inconsistent := 0, 0
	for _, o := range obs {
		if o.Framework == replay.Unsupported {
			unsupported++
		}
		if !o.Consistent {
			inconsistent++
		}
		if err := enc.Encode(o); err != nil {
			return err
		}
	}
	testFiles := map[string]bool{}
	for _, o := range obs {
		for _, f := range o.TestFiles {
			testFiles[f] = true
		}
	}
	ts, err := compliance.ImportsTypeScript(filepath.Join(rec, "work"), testFiles)
	if err != nil {
		return err
	}
	summary := map[string]any{"snapshots": len(obs), "unsupported_snapshots": unsupported, "inconsistent_snapshots": inconsistent,
		"imports_typescript": ts, "red": redSummary(rec, obs)}
	b, _ := json.MarshalIndent(summary, "", "  ")
	return os.WriteFile(filepath.Join(rec, "replay-summary.json"), b, 0o644)
}

// redSummary counts the test-first events of a record whose window shows a
// failing test (formal-plan.md 2.6, G87): test_first windows, observed
// (a snapshot in the window ran tests with the same results twice), red
// (one of those failed), and share (red over observed, nil without an
// observed window). It is nil when compliance-secondary.json is missing, an
// error, or without the windows.
func redSummary(rec string, obs []replay.Observation) map[string]any {
	b, err := os.ReadFile(filepath.Join(rec, "compliance-secondary.json"))
	if err != nil {
		return nil
	}
	var sec struct {
		Windows *[][]string `json:"test_first_windows"`
	}
	if json.Unmarshal(b, &sec) != nil || sec.Windows == nil {
		return nil
	}
	at := map[string]replay.Observation{}
	for _, o := range obs {
		at[o.Commit] = o
	}
	r := compliance.RedInWindows(*sec.Windows, func(commit string) (observed, failed bool) {
		o, ok := at[commit]
		if !ok || !o.Consistent || len(o.Tests) == 0 {
			return false, false
		}
		return true, !o.Green()
	})
	out := map[string]any{"test_first": r.TestFirst, "observed": r.Observed, "red": r.Red, "share": nil}
	if s, ok := r.Share(); ok {
		out["share"] = s
	}
	return out
}
