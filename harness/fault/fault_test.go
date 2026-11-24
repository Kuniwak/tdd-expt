package fault_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/fault"
)

func TestClassify(t *testing.T) {
	testCases := map[string]struct {
		summary string // "" means no summary file
		want    fault.Class
	}{
		"no summary (crash or power loss)": {summary: "", want: fault.HarnessSide},
		"harness error":                    {summary: `{"summary":{"Outcome":0},"error":"oracles: read: EOF"}`, want: fault.HarnessSide},
		"truncated":                        {summary: `{"summary":{"Outcome":1},"error":""}`, want: fault.AgentSide},
		"completed":                        {summary: `{"summary":{"Outcome":0},"error":""}`, want: fault.None},
		"malformed":                        {summary: `{`, want: fault.HarnessSide},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			dir := t.TempDir()
			if tc.summary != "" {
				if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(tc.summary), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// execute
			got, _ := fault.Classify(dir)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestClassify_shouldTakeATruncationWhileResendingForTheAgentSide(t *testing.T) {
	// setup: the trial was truncated at a cap while a turn that ended with an
	// error was being sent again; the pair is not redone (DR-114)
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1,"TruncatedAtError":true},"error":""}`
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(summary), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, reason := fault.Classify(dir)

	// assert
	if got != fault.AgentSide || reason != "truncated while resending a turn that ended with an error" {
		t.Errorf("want the agent side, truncated while resending, got %v, %q", got, reason)
	}
}

func TestClassify_shouldNameATruncationAtATurnStoppedAtTheTokenCap(t *testing.T) {
	// setup: the last turn was stopped in its middle at the token cap
	// (formal-plan.md 1.11), the main experiment's path that the check
	// before the freeze runs (G107, G123)
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1},"error":""}`
	turns := `{"Stage":1,"Turn":{"Completed":true}}` + "\n" + `{"Stage":2,"Turn":{"TokenCapped":true}}` + "\n"
	for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	got, reason := fault.Classify(dir)

	// assert
	if got != fault.AgentSide || reason != "truncated at a turn stopped at the token cap" {
		t.Errorf("want the agent side, at the token cap, got %v, %q", got, reason)
	}
}

func TestClassify_shouldNameATruncationAtATurnStoppedAtTheTimeLimit(t *testing.T) {
	cases := map[string]struct {
		turn, want string
	}{
		"stopped at the time limit": {`{"Stopped":true}`, "truncated at a turn stopped at the time limit"},
		// the retry budget is the wait budget's (G117)
		"stopped at the retry budget": {`{"Stopped":true,"RetryCapped":true}`, "truncated at a turn whose API retries used up the wait budget"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// setup
			dir := t.TempDir()
			summary := `{"summary":{"Outcome":1},"error":""}`
			turns := `{"Stage":1,"Turn":{"Completed":true}}` + "\n" + `{"Stage":2,"Turn":` + tc.turn + `}` + "\n"
			for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// execute
			got, reason := fault.Classify(dir)

			// assert
			if got != fault.AgentSide || reason != tc.want {
				t.Errorf("want the agent side, %q, got %v, %q", tc.want, got, reason)
			}
		})
	}
}

func TestClassify_shouldNameATruncationAtATurnWhoseRetriesUsedUpTheWaitBudget(t *testing.T) {
	// setup: the last turn's API retries used up the wait budget; the trial
	// records it as truncated at an error (G117), but the reason names the
	// retries
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1,"TruncatedAtError":true},"error":""}`
	turns := `{"Stage":1,"Turn":{"Completed":true}}` + "\n" + `{"Stage":2,"Turn":{"Stopped":true,"RetryCapped":true}}` + "\n"
	for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	got, reason := fault.Classify(dir)

	// assert
	if got != fault.AgentSide || reason != "truncated at a turn whose API retries used up the wait budget" {
		t.Errorf("want the agent side, at a turn whose retries used up the wait budget, got %v, %q", got, reason)
	}
}

func TestClassify_shouldNameATruncationAfterAWaitForTheUsageLimit(t *testing.T) {
	// setup: the trial was truncated at the end of the main experiment's
	// waits, in a wait for the usage limit (G129)
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1},"error":""}`
	turns := `{"Stage":1,"Turn":{"Completed":true}}` + "\n" + `{"Stage":2,"Turn":{"LimitedUntil":"2026-12-20T00:00:00Z"},"UsageWait":3600000000000}` + "\n"
	for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	got, reason := fault.Classify(dir)

	// assert
	if got != fault.AgentSide || reason != "truncated after a wait for the usage limit" {
		t.Errorf("want the agent side, after a wait for the usage limit, got %v, %q", got, reason)
	}
}

func TestClassify_shouldNotNameTheTokenCapForATruncationAfterTheTurn(t *testing.T) {
	// setup: an earlier turn was stopped at the token cap, but the trial
	// was truncated after its last turn, which was not
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1},"error":""}`
	turns := `{"Stage":2,"Turn":{"TokenCapped":true}}` + "\n" + `{"Stage":3,"Turn":{"Completed":true}}` + "\n"
	for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	got, reason := fault.Classify(dir)

	// assert
	if got != fault.AgentSide || reason != "truncated" {
		t.Errorf("want the agent side, truncated, got %v, %q", got, reason)
	}
}

func TestClassify_shouldNameATruncationByTheDeadline(t *testing.T) {
	cases := map[string]string{
		// a turn that was not waiting ended after 2026-12-18 0:00 (DR-120)
		"after a turn": `{"Stage":2,"Turn":{"Completed":true}}`,
		// a wait for the usage limit ended at 0:00 (G129)
		"after a wait": `{"Stage":2,"Turn":{"LimitedUntil":"2026-12-20T00:00:00Z"},"UsageWait":3600000000000}`,
		// a pause before a resend ended at 0:00 (G129)
		"after a pause": `{"Stage":2,"Turn":{"Error":"api_error: overloaded"},"ResendWait":60000000000}`,
	}
	for name, turn := range cases {
		t.Run(name, func(t *testing.T) {
			// setup
			dir := t.TempDir()
			summary := `{"summary":{"Outcome":1,"TruncatedAtError":true},"error":"","deadline":true}`
			for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turn + "\n"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// execute
			got, reason := fault.Classify(dir)

			// assert
			if got != fault.AgentSide || reason != "truncated by the deadline of the main experiment's trials (2026-12-18)" {
				t.Errorf("want the agent side, by the deadline, got %v, %q", got, reason)
			}
		})
	}
}

func TestClassify_shouldNameATurnsOwnStopBeforeTheDeadline(t *testing.T) {
	// setup: the last turn's retries used up the wait budget and it ended
	// after 0:00; it truncates the trial without the deadline too (G140)
	dir := t.TempDir()
	summary := `{"summary":{"Outcome":1,"TruncatedAtError":true},"error":"","deadline":true}`
	turns := `{"Stage":2,"Turn":{"Stopped":true,"RetryCapped":true}}` + "\n"
	for name, body := range map[string]string{"summary.json": summary, "turns.jsonl": turns} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	_, reason := fault.Classify(dir)

	// assert
	if reason != "truncated at a turn whose API retries used up the wait budget" {
		t.Errorf("want the retries named, got %q", reason)
	}
}
