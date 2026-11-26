package health_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/health"
)

func TestCheck_shouldFailAnEmptyRecord(t *testing.T) {
	// execute
	got := health.Check(t.TempDir())

	// assert
	if len(got) == 0 {
		t.Error("want failed checks, got none")
	}
}

// record writes a minimal healthy trial record with the given turns.jsonl lines.
func record(t *testing.T, turns ...string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"summary.json": `{"error":""}`, "probe.json": "{}", "network.log": "", "npm-proxy.log": "", "transcript.jsonl": "",
		"usage.jsonl": "", "harness/hook-times.tsv": "", "turns.jsonl": strings.Join(turns, "\n") + "\n",
	}
	for name, content := range files {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"claude-home", "work"} {
		_ = os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	if out, err := exec.Command("git", "init", "-q", "--bare", filepath.Join(dir, "harness", "snap.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return dir
}

const (
	completedTurn = `{"Turn":{"SessionID":"s","Tokens":{"claude-opus-5-5":{}},"Wall":1000,"ReportedCost":0.5,"SessionTotal":0.5,"Completed":true},"Cost":{"Time":1000,"Tok":0.5}}`
	// A turn that ended with an error and was sent again: its time is
	// excluded from the time cost (DR-093), so the time cost is 0.
	resentTurn = `{"Turn":{"SessionID":"s","Tokens":{"claude-opus-5-5":{}},"Wall":1000,"ReportedCost":0.25,"SessionTotal":0.75,"Completed":false,"Error":"api_error: x"},"Cost":{"Time":0,"Tok":0.25}}`
)

func TestCheck_shouldPassAHealthyRecordWithAResentTurn(t *testing.T) {
	// execute
	failed := health.Check(record(t, completedTurn, resentTurn))

	// assert
	if len(failed) != 0 {
		t.Errorf("want no failures, got %v", failed)
	}
}

func TestCheck_shouldFailACompletedTurnWithoutTimeCost(t *testing.T) {
	// setup
	zero := strings.Replace(completedTurn, `"Cost":{"Time":1000`, `"Cost":{"Time":0`, 1)

	// execute
	failed := health.Check(record(t, zero))

	// assert
	if len(failed) != 1 || !strings.Contains(failed[0], "time cost") {
		t.Errorf("want one time-cost failure, got %v", failed)
	}
}

func TestCheck_shouldFailAResentTurnWithTimeCost(t *testing.T) {
	// setup: the time of a turn that ended with an error must be left out of
	// the time cost (DR-114)
	counted := strings.Replace(resentTurn, `"Cost":{"Time":0`, `"Cost":{"Time":1000`, 1)

	// execute
	failed := health.Check(record(t, completedTurn, counted))

	// assert
	if len(failed) != 1 || !strings.Contains(failed[0], "ended with an error") {
		t.Errorf("want one failure for the errored turn's time, got %v", failed)
	}
}

func TestCheck_shouldFailWhenTheReportedCostsMissTheSessionTotal(t *testing.T) {
	// setup: per-turn costs 0.5 + 0.25 but the session total says 1.0
	resent := strings.Replace(resentTurn, `"SessionTotal":0.75`, `"SessionTotal":1.0`, 1)

	// execute
	failed := health.Check(record(t, completedTurn, resent))

	// assert
	if len(failed) != 1 || !strings.Contains(failed[0], "session total") {
		t.Errorf("want one session-total failure, got %v", failed)
	}
}

func TestCheck_shouldLeaveAStreamTurnOutOfTheCostComparison(t *testing.T) {
	// setup: a turn killed at its time cap has no reported cost
	killed := `{"Turn":{"SessionID":"s","Tokens":{"claude-opus-5-5":{}},"Wall":1000,"ReportedCost":0,"SessionTotal":0,"Stopped":true,"TokensFromStream":true},"Cost":{"Time":1000,"Tok":0.3}}`

	// execute
	failed := health.Check(record(t, completedTurn, killed))

	// assert
	if len(failed) != 0 {
		t.Errorf("want no failures, got %v", failed)
	}
}

func TestCheck_shouldAcceptARecheckScoringWithoutRecords(t *testing.T) {
	// setup: DR-096 sends a counterexample again without scoring a sample
	dir := record(t, completedTurn)
	_ = os.MkdirAll(filepath.Join(dir, "scoring", "02-001"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "scoring", "02-001", "score.json"), []byte(`{"recheck":true,"result":{"Counterexample":{"Outcome":0,"Input":"a"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	failed := health.Check(dir)

	// assert
	if len(failed) != 0 {
		t.Errorf("want no failures, got %v", failed)
	}
}

func TestCheck_shouldCompareTheCostsOfTheOtherTurnsWhenATurnHasTokensFromTheStream(t *testing.T) {
	// setup: the completed turn's price-table cost 0.9 misses its reported
	// 0.5; the killed turn is left out of the comparison.
	wrong := strings.Replace(completedTurn, `"Tok":0.5`, `"Tok":0.9`, 1)
	killed := `{"Turn":{"SessionID":"s","Tokens":{"claude-opus-5-5":{}},"Wall":1000,"ReportedCost":0,"SessionTotal":0,"Stopped":true,"TokensFromStream":true},"Cost":{"Time":1000,"Tok":0.3}}`

	// execute
	failed := health.Check(record(t, wrong, killed))

	// assert
	if len(failed) != 1 || !strings.Contains(failed[0], "price table") {
		t.Errorf("want one price-table failure, got %v", failed)
	}
}

func TestInspect_shouldNoteButNotFailTokensOfAnotherModel(t *testing.T) {
	// setup: Claude Code also reports a Haiku call, whose reported cost the
	// Opus price table does not reproduce (assumption A10).
	haiku := `{"Turn":{"SessionID":"s","Tokens":{"claude-opus-5-5":{},"claude-haiku-5-5":{"Output":1000}},"Wall":1000,"ReportedCost":0.5,"SessionTotal":0.5,"Completed":true},"Cost":{"Time":1000,"Tok":0.52}}`

	// execute
	failed, notes := health.Inspect(record(t, haiku))

	// assert
	if len(failed) != 0 || len(notes) != 1 || !strings.Contains(notes[0], "claude-haiku-5-5") {
		t.Errorf("want one note and no failures, got failed %v, notes %v", failed, notes)
	}
}

func TestInspect_shouldNoteButNotFailFilledSlots(t *testing.T) {
	// setup: a scoring whose invalid slots were filled with valid inputs
	// (formal-plan.md 1.5)
	dir := record(t, completedTurn)
	_ = os.MkdirAll(filepath.Join(dir, "scoring", "1"), 0o755)
	score := `{"report":{"Attempts":3,"Filled":2},"records":[{"Result":{"Outcome":2,"Duration":0}}]}`
	if err := os.WriteFile(filepath.Join(dir, "scoring", "1", "score.json"), []byte(score), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	failed, notes := health.Inspect(dir)

	// assert
	if len(failed) != 0 || len(notes) != 1 || !strings.Contains(notes[0], "filled") {
		t.Errorf("want one note and no failures, got failed %v, notes %v", failed, notes)
	}
}

func TestCheck_shouldNotRequireASnapshotOfAToolCallRejectedByClaudeCode(t *testing.T) {
	// setup: Claude Code refused a tool call (a permission check it could
	// not ask about in print mode); the tool did not run, so no hook ran and
	// no file changed (assumption G30).
	dir := record(t, completedTurn)
	transcript := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cat > /tmp/x"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed."}]}}
`
	if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	failed := health.Check(dir)

	// assert
	if len(failed) != 0 {
		t.Errorf("want no failures, got %v", failed)
	}
}

func TestInspect_shouldFailACallWithoutItsDurationAndNoteNothingWithoutFilledSlots(t *testing.T) {
	// setup: an accepted call (outcome 0) recorded without its duration
	dir := record(t, completedTurn)
	_ = os.MkdirAll(filepath.Join(dir, "scoring", "1"), 0o755)
	score := `{"report":{"Attempts":3,"Filled":0},"records":[{"Result":{"Outcome":0,"Duration":0}}]}`
	if err := os.WriteFile(filepath.Join(dir, "scoring", "1", "score.json"), []byte(score), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	failed, notes := health.Inspect(dir)

	// assert
	if len(failed) != 1 || !strings.Contains(failed[0], "duration") || len(notes) != 0 {
		t.Errorf("want one duration failure and no notes, got failed %v, notes %v", failed, notes)
	}
}

func TestCheck_shouldNotRequireASnapshotOfACallCutByAnInterruption(t *testing.T) {
	// setup: a tool call without a result (the turn was interrupted)
	dir := record(t, completedTurn)
	transcript := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"sleep 100"}}]}}
`
	if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	failed := health.Check(dir)

	// assert
	if len(failed) != 0 {
		t.Errorf("want no failures, got %v", failed)
	}
}

// sonnetTurn is a completed turn of Sonnet 5.5 whose token cost from the
// price table is tok and whose reported cost is 0.5.
func sonnetTurn(tok string, models ...string) string {
	var ts []string
	for _, m := range models {
		ts = append(ts, `"`+m+`":{}`)
	}
	return `{"Turn":{"SessionID":"s","Tokens":{` + strings.Join(ts, ",") + `},"Wall":1000,"ReportedCost":0.5,"SessionTotal":0.5,"Completed":true},"Cost":{"Time":1000,"Tok":` + tok + `}}`
}

// sonnetRecord is a record of the extra experiment's Sonnet 5.5 (G48).
func sonnetRecord(t *testing.T, turns ...string) string {
	t.Helper()
	dir := record(t, turns...)
	if err := os.WriteFile(filepath.Join(dir, "model.txt"), []byte("claude-sonnet-5-5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInspect_shouldCompareTheCostsOfTheRecordsModel(t *testing.T) {
	// execute: the costs agree, and differ
	failedAgree, notes := health.Inspect(sonnetRecord(t, sonnetTurn("0.5", "claude-sonnet-5-5")))
	failedDiffer, _ := health.Inspect(sonnetRecord(t, sonnetTurn("0.6", "claude-sonnet-5-5")))

	// assert: Sonnet tokens in a Sonnet record are its own, priced by its table
	if len(failedAgree) != 0 || len(notes) != 0 {
		t.Errorf("want neither failures nor notes, got %v, %v", failedAgree, notes)
	}
	if len(failedDiffer) != 1 || !strings.Contains(failedDiffer[0], "token costs from the price table") {
		t.Errorf("want the costs' difference to fail, got %v", failedDiffer)
	}
}

func TestInspect_shouldNoteTokensOfAModelOtherThanTheRecords(t *testing.T) {
	// execute: Opus tokens in a Sonnet record
	failed, notes := health.Inspect(sonnetRecord(t, sonnetTurn("0.6", "claude-sonnet-5-5", "claude-opus-5-5")))

	// assert: noted and left out of the comparison
	if len(failed) != 0 || len(notes) != 1 || !strings.Contains(notes[0], "claude-opus-5-5") || !strings.Contains(notes[0], "claude-sonnet-5-5") {
		t.Errorf("want one note naming both models and no failures, got %v, %v", failed, notes)
	}
}
