// Command compliance prints the compliance of trial records as JSON lines
// (formal-plan.md 1.12, 3.6): the test-first rate, whether the trial counts
// as having done TDD, the episodes, and the typescript mark.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func main() {
	enc := json.NewEncoder(os.Stdout)
	for _, dir := range os.Args[1:] {
		out := map[string]any{"record": dir}
		if err := report(dir, out); err != nil {
			out["error"] = err.Error()
		}
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func report(dir string, out map[string]any) error {
	calls, err := compliance.ReadTranscript(filepath.Join(dir, "transcript.jsonl"))
	if err != nil {
		return err
	}
	events, err := compliance.Extract(calls, compliance.Snapshots{GitDir: filepath.Join(dir, "harness", "snap.git")})
	if err != nil {
		return err
	}
	episodes := compliance.Episodes(events)
	rate := compliance.TestFirstRate(episodes)
	behavioral, red := 0, 0
	for _, e := range episodes {
		if e.Behavioral {
			behavioral++
		}
		if e.Red {
			red++
		}
	}
	ts, err := compliance.ImportsTypeScript(filepath.Join(dir, "work"))
	if err != nil {
		return err
	}
	out["test_first_rate"], out["did_tdd"] = rate, compliance.DidTDD(rate)
	out["episodes"], out["behavioral_episodes"], out["episodes_with_red"] = len(episodes), behavioral, red
	out["imports_typescript"] = ts
	return nil
}
