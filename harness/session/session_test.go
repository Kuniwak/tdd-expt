package session_test

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/session"
)

func stub(t *testing.T, transcript io.Writer) session.Spec {
	t.Helper()
	path, err := filepath.Abs("testdata/stub-claude.sh")
	if err != nil {
		t.Fatal(err)
	}
	return session.Spec{
		Command: path, Dir: t.TempDir(), Env: []string{}, Model: "claude-opus-5-5",
		ToolLimit: 500 * time.Millisecond, KillGrace: time.Second, Signal: session.LocalSignal, Transcript: transcript, Stderr: io.Discard,
	}
}

func TestRun_shouldCollectACompletedTurn(t *testing.T) {
	// setup
	var transcript bytes.Buffer
	spec := stub(t, &transcript)

	// execute
	got, err := spec.Run("", "hello", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := cost.Tokens{Input: 4, Output: 90, CacheRead: 37602, CacheWrite1h: 14241}
	if got.ReportedCost != 0.1232644 || got.SessionTotal != 0.5 {
		t.Errorf("want this turn's reported cost and the session total, got %v and %v", got.ReportedCost, got.SessionTotal)
	}
	if got.SessionID != "new-session" || !got.Completed || got.Interrupted || got.LimitedUntil != nil ||
		got.Tokens["claude-opus-5-5"] != want || len(got.ToolCalls) != 1 || got.ToolCalls[0].Name != "Write" {
		t.Errorf("unexpected turn %+v", got)
	}
	if bytes.Count(transcript.Bytes(), []byte("\n")) != 5 {
		t.Errorf("want 5 transcript lines, got %q", transcript.String())
	}
}

func TestRun_shouldResumeTheSession(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("s-42", "next", time.Minute)

	// assert
	if err != nil || got.SessionID != "s-42" {
		t.Errorf("want session s-42, got (%+v, %v)", got, err)
	}
}

func TestRun_shouldInterruptAToolCallPastTheLimit(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	start := time.Now()

	// execute
	got, err := spec.Run("", "prompt", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got.Interrupted || got.Completed || time.Since(start) > 10*time.Second {
		t.Errorf("want an interrupted turn soon after the limit, got %+v after %v", got, time.Since(start))
	}
}

func TestRun_shouldReportTheUsageLimit(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "limit", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.LimitedUntil == nil || !got.LimitedUntil.Equal(time.Unix(1795315800, 0)) || got.Completed {
		t.Errorf("want a limited turn, got %+v", got)
	}
}

func TestRun_shouldNoticeAUsageLimitReportedAsAnAPIError(t *testing.T) {
	// setup: the refusal at the seven-day window comes without a
	// rate_limit_event (G126)
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "weeklimit", time.Minute)

	// assert: a limited turn, not one to send again
	if err != nil {
		t.Fatal(err)
	}
	if got.LimitedUntil == nil || !got.LimitedUntil.Equal(time.Unix(1795315800, 0)) || got.ResetUnknown || got.Completed || got.EndedWithError() {
		t.Errorf("want a turn limited until the reset, got %+v", got)
	}
}

func TestRun_shouldWaitAnHourForAUsageLimitWithoutItsReset(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	before := time.Now()

	// execute
	got, err := spec.Run("", "weeklimitnoreset", time.Minute)

	// assert: limited for an hour from the refusal (G127)
	if err != nil {
		t.Fatal(err)
	}
	if got.LimitedUntil == nil || !got.ResetUnknown || got.LimitedUntil.Before(before.Add(session.UnknownResetWait)) || got.LimitedUntil.After(time.Now().Add(session.UnknownResetWait)) || got.EndedWithError() {
		t.Errorf("want a turn limited for an hour, got %+v", got)
	}
	if session.UnknownResetWait != time.Hour {
		t.Errorf("want an hour, got %v", session.UnknownResetWait)
	}
}

func TestRun_shouldSendAgainARateLimitThatIsNotTheUsageLimit(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "ratelimit", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.LimitedUntil != nil || !got.EndedWithError() {
		t.Errorf("want a turn that ended with an error, got %+v", got)
	}
}

func TestRun_shouldStopATurnAtItsTimeLimit(t *testing.T) {
	// setup: tool calls may run long, but the turn may not.
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour

	// execute
	got, err := spec.Run("", "hang", 500*time.Millisecond)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.RetryCapped || got.Interrupted || got.Wall > 10*time.Second {
		t.Errorf("want a turn stopped at its time limit, got %+v", got)
	}
}

func TestRun_shouldNotCompleteATurnEndedByAnAPIError(t *testing.T) {
	// setup: Claude Code reports subtype "success" with is_error for a turn
	// it could not finish because the API was unreachable.
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "apierror", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Completed || got.Error != "api_error: connection_failed" {
		t.Errorf("want an incomplete turn with the API error, got %+v", got)
	}
}

func TestRun_shouldKeepTheResultSubtypeOfATurnStoppedByTheBudget(t *testing.T) {
	// setup: Claude Code ends the turn at --max-budget-usd (G8 as DR-108
	// revised it counts these stops).
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "budget", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Completed || got.ResultSubtype != "error_max_budget_usd" {
		t.Errorf("want an incomplete turn with the budget subtype, got %+v", got)
	}
}

func TestRun_shouldNotInterruptASubagentCall(t *testing.T) {
	// setup: a subagent call stays open longer than the tool limit; the
	// limit applies to the tool calls inside it instead.
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.Run("", "subagent", time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Interrupted || !got.Completed {
		t.Errorf("want a completed turn without intervention, got %+v", got)
	}
}

func TestRunLimited_shouldStopATurnWhenItsTokenCostReachesTheLimit(t *testing.T) {
	// setup: the stub spends 20 dollars per API call; the limit is 30, so the
	// turn stops after the second call (the repeated first message counts once).
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	got, err := spec.RunLimited("", "spend", time.Minute, 30, 0)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got.TokenCapped || got.Interrupted || got.Stopped || got.Wall > 10*time.Second {
		t.Errorf("want a turn stopped by its token cost, got %+v", got)
	}
}

func TestRunLimited_shouldNotStopBelowTheLimit(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	got, err := spec.RunLimited("", "hello", time.Minute, 30, 0)

	// assert
	if err != nil || got.TokenCapped || !got.Completed {
		t.Errorf("want a completed turn, got %+v (%v)", got, err)
	}
}

func TestRunLimited_shouldKeepTheStreamUsageWhenNoResultArrives(t *testing.T) {
	// setup: the "spend" stub exits on SIGINT without a result event.
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	got, err := spec.RunLimited("", "spend", time.Minute, 30, 0)

	// assert: two distinct messages of 1,000,000 output tokens each
	if err != nil {
		t.Fatal(err)
	}
	if !got.TokensFromStream || got.Tokens["claude-opus-5-5"].Output != 2000000 {
		t.Errorf("want 2,000,000 output tokens from the stream, got %+v (from stream %v)", got.Tokens, got.TokensFromStream)
	}
}

func TestRunLimited_shouldCountTheFinalOutputOfAMessage(t *testing.T) {
	// setup: the assistant event carries 1 output token, the message's
	// final usage 1,000,000 (20 dollars).
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	got, err := spec.RunLimited("", "partial", time.Minute, 10, 0)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got.TokenCapped || got.Tokens["claude-opus-5-5"].Output != 1000000 {
		t.Errorf("want the turn capped with 1,000,000 output tokens, got capped %v, %+v", got.TokenCapped, got.Tokens)
	}
}

func TestRunLimited_shouldKeepOnlyTheMessageEventsOfPartialMessages(t *testing.T) {
	// setup
	var transcript bytes.Buffer
	spec := stub(t, &transcript)
	spec.ToolLimit = time.Hour
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	if _, err := spec.RunLimited("", "partial", time.Minute, 10, 0); err != nil {
		t.Fatal(err)
	}

	// assert
	got := transcript.String()
	if !strings.Contains(got, "message_start") || !strings.Contains(got, "message_delta") || strings.Contains(got, "content_block_delta") {
		t.Errorf("want message_start and message_delta without content deltas, got %s", got)
	}
}

func TestTurn_EndedWithError(t *testing.T) {
	reset := time.Unix(1795315800, 0)
	testCases := map[string]struct {
		turn session.Turn
		want bool
	}{
		"an error result":                    {turn: session.Turn{Error: "api_error: overloaded"}, want: true},
		"no result":                          {turn: session.Turn{}, want: true},
		"completed":                          {turn: session.Turn{Completed: true}, want: false},
		"interrupted by the harness":         {turn: session.Turn{Interrupted: true}, want: false},
		"stopped at the time limit":          {turn: session.Turn{Stopped: true}, want: false},
		"stopped at the token limit":         {turn: session.Turn{TokenCapped: true}, want: false},
		"stopped by the usage limit":         {turn: session.Turn{LimitedUntil: &reset}, want: false},
		"stopped by the usage limit, failed": {turn: session.Turn{LimitedUntil: &reset, Error: "rate_limit"}, want: false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.turn.EndedWithError()

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestRunLimited_shouldNotCountTheRetriesTowardTheTimeLimitWithARetryBudget(t *testing.T) {
	// setup: Claude Code retries an API call for 2 seconds; the turn's time
	// limit is 1 second, and the retries have a budget of a minute (G115)
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour

	// execute
	got, err := spec.RunLimited("", "retry", time.Second, 30, time.Minute)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Stopped || !got.Completed || got.RetryWait < 1500*time.Millisecond || got.RetryWait > got.Wall {
		t.Errorf("want a completed turn with about 2 seconds of retries, got %+v", got)
	}
}

func TestRunLimited_shouldStopATurnWhoseRetriesUseItsRetryBudget(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour

	// execute
	got, err := spec.RunLimited("", "retry", time.Minute, 30, 500*time.Millisecond)

	// assert: the retries reach their budget, and the turn is stopped
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || !got.RetryCapped || got.Completed || got.RetryWait < 500*time.Millisecond || got.Wall > 1500*time.Millisecond {
		t.Errorf("want a turn stopped after half a second of retries, got %+v", got)
	}
}

func TestRunLimited_shouldCountTheRetriesTowardTheTimeLimitWithoutARetryBudget(t *testing.T) {
	// setup: the pilot's turns have no retry budget
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour

	// execute
	got, err := spec.RunLimited("", "retry", 500*time.Millisecond, 30, 0)

	// assert: stopped at the time limit, with the retries measured
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.RetryCapped || got.Completed || got.RetryWait < 400*time.Millisecond || got.Wall > 1500*time.Millisecond {
		t.Errorf("want a turn stopped at the time limit in its retries, got %+v", got)
	}
}

func TestRunLimited_shouldMeasureNoRetryInATurnWithout(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)

	// execute
	got, err := spec.RunLimited("", "hello", time.Minute, 30, time.Minute)

	// assert
	if err != nil || !got.Completed || got.RetryWait != 0 {
		t.Errorf("want a completed turn without retries, got %+v, %v", got, err)
	}
}

func TestRunLimited_shouldGoOnCountingTheTimeLimitAfterTheRetries(t *testing.T) {
	// setup: a second of retries, then a tool call that hangs; the turn's
	// time limit of a second runs only outside the retries
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour

	// execute
	got, err := spec.RunLimited("", "retryhang", time.Second, 30, time.Minute)

	// assert: stopped about 2 seconds after the start
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.RetryCapped || got.Wall < 1800*time.Millisecond || got.Wall > 3*time.Second || got.RetryWait < 900*time.Millisecond || got.RetryWait > 1500*time.Millisecond {
		t.Errorf("want a turn stopped a second after its retries, got %+v", got)
	}
}

func TestRunLimited_shouldExtendTheTimeLimitByTheTimeOfTheHooks(t *testing.T) {
	// setup: the harness's hooks took a second of the turn, which the time
	// cost leaves out (formal-plan.md 1.10, G125)
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Hooks = func() time.Duration { return time.Second }

	// execute
	got, err := spec.RunLimited("", "hang", 500*time.Millisecond, 30, 0)

	// assert: stopped about a second and a half after the start
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.RetryCapped || got.Wall < 1400*time.Millisecond || got.Wall > 3*time.Second {
		t.Errorf("want a turn stopped a second after its time limit, got %+v", got)
	}
}

func TestRunLimited_shouldExtendTheTimeLimitByTheTimeOfTheHooksAfterTheRetries(t *testing.T) {
	// setup: a second of retries, which have their own budget, then a tool
	// call that hangs; the hooks took a second
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Hooks = func() time.Duration { return time.Second }

	// execute
	got, err := spec.RunLimited("", "retryhang", time.Second, 30, time.Minute)

	// assert: stopped about 3 seconds after the start
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.RetryCapped || got.Wall < 2800*time.Millisecond || got.Wall > 4500*time.Millisecond {
		t.Errorf("want a turn stopped 3 seconds after the start, got %+v", got)
	}
}

func TestRunLimited_shouldNotExtendTheRetryBudgetByTheTimeOfTheHooks(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Hooks = func() time.Duration { return time.Second }

	// execute
	got, err := spec.RunLimited("", "retry", time.Minute, 30, 500*time.Millisecond)

	// assert: the retries reach their budget, and the turn is stopped
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || !got.RetryCapped || got.Wall > 1300*time.Millisecond {
		t.Errorf("want a turn stopped after half a second of retries, got %+v", got)
	}
}

func TestRunLimited_shouldCountTheTimeOfReadingTheHooksTowardTheTimeLimit(t *testing.T) {
	// setup: reading the hooks' time takes half a second, and the hooks
	// took 2 seconds
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Hooks = func() time.Duration {
		time.Sleep(500 * time.Millisecond)
		return 2 * time.Second
	}

	// execute
	got, err := spec.RunLimited("", "hang", 500*time.Millisecond, 30, 0)

	// assert: the limit, half a second, is extended by the 2 seconds of
	// the hooks, and the reads count toward it, so the turn is stopped 3
	// seconds after the start; it then takes the kill grace of a second to
	// exit. Without counting the reads, it would be stopped at 4 seconds.
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stopped || got.Wall < 3800*time.Millisecond || got.Wall >= 4600*time.Millisecond {
		t.Errorf("want a turn stopped 3 seconds after the start, got %+v", got)
	}
}

func TestRun_shouldCompleteATurnWithAPermissionDeniedEvent(t *testing.T) {
	// setup: the safety check of Claude Code 2.1.330 refused a command
	var transcript bytes.Buffer
	spec := stub(t, &transcript)

	// execute
	got, err := spec.Run("", "denied", time.Minute)

	// assert: the event of another shape is kept, not taken for a broken stream
	if err != nil || !got.Completed {
		t.Fatalf("want a completed turn, got (%+v, %v)", got, err)
	}
	if !strings.Contains(transcript.String(), "permission_denied") {
		t.Errorf("want the event in the transcript, got %q", transcript.String())
	}
}

func TestRun_shouldReturnAfterAMalformedEventFollowedByMoreOutputThanAPipeHolds(t *testing.T) {
	// setup
	spec := stub(t, io.Discard)
	done := make(chan error, 1)

	// execute
	go func() {
		_, err := spec.Run("", "garbled", time.Minute)
		done <- err
	}()

	// assert: the error comes back instead of waiting for Claude Code forever
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "malformed") {
			t.Errorf("want the malformed event, got %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestRunLimited_shouldRecordTheTokensOfEachAPICallInOrder(t *testing.T) {
	// setup: the "partial" stub makes one call whose final output is
	// 1,000,000 tokens; the "spend" stub makes two (the first repeated)
	spec := stub(t, io.Discard)
	spec.ToolLimit = time.Hour
	spec.Pricing = cost.Model{Prices: cost.Opus55}

	// execute
	one, err1 := spec.RunLimited("", "partial", time.Minute, 30, 0)
	two, err2 := spec.RunLimited("", "spend", time.Minute, 30, 0)

	// assert: a call by price card of Haiku 5.5 needs each call's prompt
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	want := cost.Tokens{Output: 1000000}
	if len(one.Calls) != 1 || one.Calls[0] != want {
		t.Errorf("want one call of %+v, got %+v", want, one.Calls)
	}
	if len(two.Calls) != 2 || two.Calls[0] != want || two.Calls[1] != want {
		t.Errorf("want two calls of %+v, got %+v", want, two.Calls)
	}
}

func TestRun_shouldSendNoSignalAfterTheTurnEnded(t *testing.T) {
	// setup: the "prompt" stub exits at once on SIGINT, so the turn ends
	// before the SIGKILL that follows an interruption by KillGrace. A
	// SIGKILL sent after the turn ended reaches the next turn's Claude Code
	// in the container (pkill), which then dies before its first event
	// (Sonnet 5.5's calibration pair 321).
	spec := stub(t, io.Discard)
	var mu sync.Mutex
	var ended bool
	var late []syscall.Signal
	signal := spec.Signal
	spec.Signal = func(pgid int, sig syscall.Signal) {
		mu.Lock()
		if ended {
			late = append(late, sig)
		}
		mu.Unlock()
		signal(pgid, sig)
	}

	// execute
	got, err := spec.Run("", "prompt", time.Minute)
	mu.Lock()
	ended = true
	mu.Unlock()
	time.Sleep(spec.KillGrace + 500*time.Millisecond)

	// assert
	if err != nil || !got.Interrupted {
		t.Fatalf("want an interrupted turn, got %+v (%v)", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(late) != 0 {
		t.Errorf("want no signal after the turn ended, got %v", late)
	}
}

func TestRun_shouldSendTheMessageOnStandardInputWhenAsked(t *testing.T) {
	// setup: a message longer than one argument may be (the coder's prompts)
	spec := stub(t, io.Discard)
	spec.MessageOnStdin = true

	// execute
	got, err := spec.Run("", "stdin-only", time.Minute)

	// assert
	if err != nil || !got.Completed {
		t.Errorf("want a completed turn from a message on standard input, got (%+v, %v)", got, err)
	}
}
