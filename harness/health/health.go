// Package health checks a trial record for harness faults without looking at
// any outcome (formal-plan.md 3.1, 3.2: the shakedown looks at harness health
// only).
package health

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// Check returns the failed checks of a trial record directory.
func Check(dir string) []string {
	failed, _ := Inspect(dir)
	return failed
}

// Inspect returns the failed checks of a trial record directory, which are
// harness faults, and notes on what the agent or a legitimate procedure
// caused, which are recorded without redoing the pair: tokens of a model
// other than Opus 5.5 (assumption A10) and invalid slots filled with valid
// inputs (formal-plan.md 1.5).
func Inspect(dir string) (failed, notes []string) {
	fail := func(format string, args ...any) { failed = append(failed, fmt.Sprintf(format, args...)) }
	note := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, args...)) }

	var sum struct {
		Error string `json:"error"`
	}
	if err := readJSON(filepath.Join(dir, "summary.json"), &sum); err != nil {
		fail("summary: %v", err)
	} else if sum.Error != "" {
		fail("harness fault: %s", sum.Error)
	}
	for _, f := range []string{"probe.json", "network.log", "npm-proxy.log", "transcript.jsonl", "turns.jsonl", "usage.jsonl", "harness/snap.git", "harness/hook-times.tsv", "claude-home", "work"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			fail("missing %s", f)
		}
	}
	turns, err := readLines(filepath.Join(dir, "turns.jsonl"))
	if err != nil {
		fail("turns: %v", err)
	}
	if len(turns) == 0 {
		fail("no turns")
	}
	var reported, computed, compared, total float64
	for i, line := range turns {
		var e struct {
			Turn struct {
				SessionID        string
				Tokens           map[string]json.RawMessage
				Wall             int64
				ReportedCost     float64
				SessionTotal     float64
				Completed        bool
				Interrupted      bool
				Stopped          bool
				TokenCapped      bool
				LimitedUntil     *string
				TokensFromStream bool
			}
			Cost struct {
				Time int64
				Tok  float64
			}
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			fail("turn %d: %v", i, err)
			continue
		}
		reported += e.Turn.ReportedCost
		// The price table reproduces the reported cost only for Opus tokens
		// counted from the result event.
		opusOnly := true
		for m := range e.Turn.Tokens {
			if m != "claude-opus-5-5" {
				opusOnly = false
				note("turn %d: tokens of model %s, counted at the Opus price", i, m)
			}
		}
		if !e.Turn.TokensFromStream && opusOnly {
			computed += e.Cost.Tok
			compared += e.Turn.ReportedCost
		}
		if e.Turn.SessionTotal > 0 {
			total = e.Turn.SessionTotal
		}
		// A turn that ended with an error and was sent again has its time
		// excluded from the time cost (DR-093).
		resent := !e.Turn.Completed && !e.Turn.Interrupted && !e.Turn.Stopped && !e.Turn.TokenCapped && e.Turn.LimitedUntil == nil
		if e.Turn.SessionID == "" || e.Turn.Wall <= 0 || e.Cost.Time <= 0 && !resent || e.Cost.Time < 0 {
			fail("turn %d: missing session, wall time, or time cost", i)
		}
	}
	// Token costs are per turn: their sum equals the session's cumulative
	// cost, and the cost computed from the price table equals the reported one.
	// A turn killed before its result event has no reported cost and is not
	// in the session total (checked on the real agent image); its tokens come
	// from the stream and are left out of the price-table sum.
	if math.Abs(reported-total) > 1e-6*max(1, total) {
		fail("per-turn reported costs sum to %.6f, but the session total is %.6f", reported, total)
	}
	if math.Abs(computed-compared) > 1e-6*max(1, compared) {
		fail("token costs from the price table sum to %.6f, but Claude Code reported %.6f", computed, compared)
	}
	scorings, _ := filepath.Glob(filepath.Join(dir, "scoring", "*", "score.json"))
	for _, s := range scorings {
		var sc struct {
			Recheck bool `json:"recheck"`
			Report  struct{ Attempts, Filled int }
			Records []struct {
				Result struct {
					Outcome  int
					Duration int64
				}
			}
		}
		if err := readJSON(s, &sc); err != nil {
			fail("%s: %v", s, err)
			continue
		}
		if sc.Recheck {
			continue // DR-096: the counterexample sent again, no sample scored
		}
		if len(sc.Records) == 0 || sc.Report.Attempts == 0 {
			fail("%s: empty scoring", s)
		}
		for _, rec := range sc.Records {
			if (rec.Result.Outcome == 0 || rec.Result.Outcome == 1) && rec.Result.Duration <= 0 {
				fail("%s: a call of parse without its duration", s)
				break
			}
		}
		if sc.Report.Filled > 0 {
			note("%s: %d invalid slots filled with valid inputs", s, sc.Report.Filled)
		}
	}
	calls, err := compliance.ReadTranscript(filepath.Join(dir, "transcript.jsonl"))
	if err != nil {
		fail("transcript: %v", err)
	}
	commits, err := compliance.Snapshots{GitDir: filepath.Join(dir, "harness", "snap.git")}.Commits()
	if err != nil {
		fail("snapshots: %v", err)
	}
	hooks, _ := readLines(filepath.Join(dir, "harness", "hook-times.tsv"))
	missing := 0
	for _, c := range calls {
		if c.Result == "" && !c.IsError {
			continue // a call cut by an interruption has no result and may have no snapshot
		}
		if c.IsError && strings.HasPrefix(c.Result, "<tool_use_error>") {
			continue // rejected by validation before running: no hook runs and no file changes
		}
		if c.IsError && strings.HasPrefix(c.Result, "The user doesn't want to proceed with this tool use.") {
			continue // refused by Claude Code's permission check: the tool did not run (G30)
		}
		if _, ok := commits[c.ID]; !ok && !strings.HasPrefix(c.Name, "mcp__") {
			missing++
		}
	}
	if missing > 0 {
		fail("%d tool calls without a snapshot", missing)
	}
	if len(hooks) < len(commits) {
		fail("%d hook times for %d snapshots", len(hooks), len(commits))
	}
	return failed, notes
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			out = append(out, sc.Text())
		}
	}
	return out, sc.Err()
}
