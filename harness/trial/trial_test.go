package trial_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// fake records the messages sent and replays scripted turns and scores.
type fake struct {
	messages []string
	maxToks  []float64
	retries  []time.Duration      // the retry budget passed with each turn
	walls    []time.Duration      // the time limit passed with each turn
	turns    map[int]session.Turn // by message index; default completed
	failAt   map[int]bool         // scoring index -> counterexample
	scorings int
	slept    []time.Time
	paused   []time.Duration
	checks   int
	broken   error // returned by the check of the harness's components
}

func (f *fake) config(truncated trial.Truncated) trial.Config {
	return trial.Config{
		Type:    stage.TypeA,
		Pricing: cost.Model{Prices: cost.Prices{Input: 1e6}},
		Turn: func(sid, msg string, maxWall time.Duration, maxTok float64, maxRetry time.Duration) (session.Turn, error) {
			i := len(f.messages)
			f.messages = append(f.messages, msg)
			f.maxToks = append(f.maxToks, maxTok)
			f.walls = append(f.walls, maxWall)
			f.retries = append(f.retries, maxRetry)
			t, ok := f.turns[i]
			if !ok {
				t = session.Turn{Completed: true}
			}
			t.SessionID = "s"
			t.Tokens = map[string]cost.Tokens{"m": {Input: 1}}
			if t.Wall == 0 {
				t.Wall = time.Second
			}
			return t, nil
		},
		Score: func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
			i := f.scorings
			f.scorings++
			if f.failAt[i] {
				return protocol.Result{Counterexample: &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}}, nil
			}
			return protocol.Result{}, nil
		},
		HookTime: func() time.Duration { return 0 },
		Sleep:    func(until time.Time) { f.slept = append(f.slept, until) },
		Pause: func(d time.Duration) time.Duration {
			f.paused = append(f.paused, d)
			return d
		},
		Check: func() error {
			f.checks++
			return f.broken
		},
		Truncated:    truncated,
		TimeLeft:     func(int, cost.Cost, time.Duration) time.Duration { return time.Hour },
		TokLeft:      func(_ int, spent cost.Cost) float64 { return 100 - spent.Tok },
		FirstStage:   stage.FirstJSDoc,
		FirstMessage: stage.Request(stage.TypeA, stage.FirstJSDoc),
		LastStage:    stage.Count,
		Scope:        protocol.ScopeOf,
		Log:          func(trial.Entry) error { return nil },
	}
}

func never(int, cost.Cost, time.Duration, int) bool { return false }

func TestRun_shouldCompleteAllStages(t *testing.T) {
	// setup
	f := &fake{}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.Completed || sum.Stage != stage.Count || len(f.messages) != stage.Count ||
		f.messages[1] != stage.Request(stage.TypeA, 2) || sum.PerStage[5] != (cost.Cost{Tok: 1, Time: time.Second}) {
		t.Errorf("unexpected summary %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldSendBackAFailure(t *testing.T) {
	// setup
	f := &fake{failAt: map[int]bool{0: true}}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := (&protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}).Message()
	if f.messages[1] != want || sum.SendBacks[1] != 1 || sum.PerStage[1].Tok != 2 {
		t.Errorf("want a send-back at stage 1, got messages %q, summary %+v", f.messages[:2], sum)
	}
}

func TestRun_shouldAskWhatItIsWaitingForAfterAnInterruption(t *testing.T) {
	// setup
	f := &fake{turns: map[int]session.Turn{0: {Interrupted: true}}}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if f.messages[1] != protocol.Interrupt || sum.Interventions != 1 || f.scorings != stage.Count {
		t.Errorf("want an intervention without scoring, got messages %q, %d scorings", f.messages[:2], f.scorings)
	}
}

func TestRun_shouldWaitAndResumeAfterTheUsageLimit(t *testing.T) {
	// setup
	reset := time.Unix(1795315800, 0)
	f := &fake{turns: map[int]session.Turn{0: {LimitedUntil: &reset}}}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(f.slept) != 1 || !f.slept[0].Equal(reset) || f.messages[1] != protocol.Resume || sum.UsageLimits != 1 {
		t.Errorf("want a wait and a resume, got slept %v, messages %q", f.slept, f.messages[:2])
	}
}

func TestRun_shouldTruncateWhenTheCapIsReached(t *testing.T) {
	// setup: the token cost of stage 2 reaches the cap at its third turn.
	f := &fake{failAt: map[int]bool{1: true, 2: true}}
	truncated := func(k int, spent cost.Cost, _ time.Duration, _ int) bool { return k == 2 && spent.Tok >= 3 }

	// execute
	sum, err := f.config(truncated).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 2 || len(f.messages) != 4 {
		t.Errorf("want truncation at stage 2 after 4 turns, got %+v after %d", sum, len(f.messages))
	}
}

func TestRun_shouldEndAtTheLastStage(t *testing.T) {
	// setup
	f := &fake{}
	c := f.config(never)
	c.LastStage = 3

	// execute
	sum, err := c.Run()

	// assert
	if err != nil || sum.Outcome != trial.Completed || sum.Stage != 3 || len(f.messages) != 3 {
		t.Errorf("want completion at stage 3, got (%+v, %v) after %d messages", sum, err, len(f.messages))
	}
}

func TestRun_shouldStopAtTheSendBackThatReachesTheLimit(t *testing.T) {
	// setup: every scoring fails; the pilot stops at the second send-back.
	f := &fake{failAt: map[int]bool{0: true, 1: true, 2: true, 3: true}}
	truncated := func(_ int, _ cost.Cost, _ time.Duration, sendBacks int) bool { return sendBacks >= 2 }

	// execute
	sum, err := f.config(truncated).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || len(f.messages) != 2 || sum.SendBacks[1] != 2 {
		t.Errorf("want truncation without sending the second send-back, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldResendAfterATurnThatEndsWithoutCompleting(t *testing.T) {
	// setup: the first two turns end with an error; the third completes.
	f := &fake{turns: map[int]session.Turn{0: {Error: "api_error: connection_failed"}, 1: {Error: "api_error: overloaded"}}}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	first := stage.Request(stage.TypeA, 1)
	if f.messages[1] != first || f.messages[2] != first || sum.Resends != 2 || sum.PerStage[1].Time != time.Second {
		t.Errorf("want the request sent again twice, with the errored turns' time excluded, got %q, %+v", f.messages[:3], sum)
	}
}

func TestRun_shouldPassTheTokenBudgetLeftAtTheStage(t *testing.T) {
	// setup: every turn costs 1 dollar; the first stage is sent back once.
	f := &fake{failAt: map[int]bool{0: true}}

	// execute
	_, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if f.maxToks[0] != 100 || f.maxToks[1] != 99 || f.maxToks[2] != 100 {
		t.Errorf("want 100, 99 (second turn of stage 1), 100 (stage 2), got %v", f.maxToks[:3])
	}
}

func TestRun_shouldTruncateATurnStoppedAtTheTokenCap(t *testing.T) {
	// setup: the first turn is stopped at the token cap; nothing else truncates.
	f := &fake{turns: map[int]session.Turn{0: {TokenCapped: true}}}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != stage.FirstJSDoc || sum.Resends != 0 || len(f.messages) != 1 {
		t.Errorf("want truncation at the first stage without resending, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldTruncateATurnStoppedAtTheTimeLimit(t *testing.T) {
	cases := map[string]time.Duration{
		// the pilot's run time (formal-plan.md 1.11): no wait budget
		"without a wait budget": 0,
		// the main experiment's stage time cap
		"with a wait budget": time.Hour,
	}
	for name, budget := range cases {
		t.Run(name, func(t *testing.T) {
			// setup: the harness stopped the first turn at its time limit;
			// the hooks' time leaves the time cost below the limit, so the
			// check after the turn does not truncate
			f := &fake{turns: map[int]session.Turn{0: {Stopped: true}}}
			cfg := f.config(never)
			cfg.WaitBudget = budget

			// execute
			sum, err := cfg.Run()

			// assert: truncated at the stage without scoring the turn,
			// not while waiting on the API
			if err != nil {
				t.Fatal(err)
			}
			if sum.Outcome != trial.TruncatedAt || sum.Stage != stage.FirstJSDoc || sum.TruncatedAtError || f.scorings != 0 || len(f.messages) != 1 {
				t.Errorf("want truncation at the first stage after one turn, got %+v after %d messages and %d scorings", sum, len(f.messages), f.scorings)
			}
		})
	}
}

func TestRun_shouldTruncateWhenTheLimitsAreReachedInAUsageLimitWait(t *testing.T) {
	for _, completed := range []bool{false, true} {
		// setup: the usage limit stopped the first turn, and the wait ends
		// at the end of the main experiment's waits (G129)
		until := time.Now().Add(time.Hour)
		f := &fake{turns: map[int]session.Turn{0: {LimitedUntil: &until, Completed: completed}}}
		cfg := f.config(func(int, cost.Cost, time.Duration, int) bool { return len(f.slept) > 0 })

		// execute
		sum, err := cfg.Run()

		// assert: truncated at the stage without another turn or a scoring
		if err != nil {
			t.Fatal(err)
		}
		if sum.Outcome != trial.TruncatedAt || sum.Stage != stage.FirstJSDoc || sum.UsageLimits != 1 || sum.TruncatedAtError || len(f.messages) != 1 || f.scorings != 0 {
			t.Errorf("completed %v: want truncation at the first stage after the wait, got %+v after %d messages and %d scorings", completed, sum, len(f.messages), f.scorings)
		}
	}
}

func TestRun_shouldStartAtTheGivenStageWithTheGivenMessage(t *testing.T) {
	// setup: a trial of the pilot b starts at stage 11 of an existing project
	// and ends at stage 13.
	f := &fake{}
	cfg := f.config(never)
	cfg.FirstStage, cfg.FirstMessage, cfg.LastStage = 11, "opening", 13

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"opening", stage.Request(stage.TypeA, 12), stage.Request(stage.TypeA, 13)}
	if len(f.messages) != len(want) || f.messages[0] != want[0] || f.messages[1] != want[1] || f.messages[2] != want[2] {
		t.Errorf("want messages %q, got %q", want, f.messages)
	}
	if sum.Outcome != trial.Completed || sum.Stage != 13 || len(sum.PerStage) != 3 || sum.PerStage[11].Tok != 1 {
		t.Errorf("want stages 11 to 13 completed, got %+v", sum)
	}
}

func TestRun_shouldRefuseAFirstStageOutsideTheTrial(t *testing.T) {
	for name, first := range map[string]int{"unset": 0, "after the last stage": 6} {
		t.Run(name, func(t *testing.T) {
			// setup
			f := &fake{}
			cfg := f.config(never)
			cfg.FirstStage, cfg.LastStage = first, 5

			// execute
			_, err := cfg.Run()

			// assert
			if err == nil || len(f.messages) != 0 {
				t.Errorf("want an error before any turn, got %v after %d messages", err, len(f.messages))
			}
		})
	}
}

func TestRun_shouldRunATrialOfOneStage(t *testing.T) {
	// setup: the first stage is the last, as in a trial of the pilot b that
	// asks for one change only.
	f := &fake{}
	cfg := f.config(never)
	cfg.FirstStage, cfg.FirstMessage, cfg.LastStage = 12, "opening", 12

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.Completed || sum.Stage != 12 || len(f.messages) != 1 {
		t.Errorf("want stage 12 completed after one message, got %+v after %d messages", sum, len(f.messages))
	}
}

// failing returns n turns that end with the error, from message index from.
func failing(turns map[int]session.Turn, from, n int, reason string) map[int]session.Turn {
	if turns == nil {
		turns = map[int]session.Turn{}
	}
	for i := from; i < from+n; i++ {
		turns[i] = session.Turn{Error: reason}
	}
	return turns
}

func TestRun_shouldResendWithoutALimitUntilTheTurnRecovers(t *testing.T) {
	// setup: the first 12 turns end with an error (DR-114: no limit on resends)
	f := &fake{turns: failing(nil, 0, 12, "api_error: overloaded")}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	first := stage.Request(stage.TypeA, 1)
	for i := 0; i <= 12; i++ {
		if f.messages[i] != first {
			t.Fatalf("want the request sent 13 times, got %q at %d", f.messages[i], i)
		}
	}
	if sum.Outcome != trial.Completed || sum.Resends != 12 || f.checks != 12 || sum.SendBacks[1] != 0 || sum.PerStage[1].Time != time.Second {
		t.Errorf("want 12 resends after 12 checks, no send-back, and the errored turns' time excluded, got %+v after %d checks", sum, f.checks)
	}
}

func TestRun_shouldPauseLongerBetweenResendsUpToTheLongestPause(t *testing.T) {
	// setup: 7 turns in a row end with an error, then one completes, then
	// one more ends with an error
	f := &fake{turns: failing(failing(nil, 0, 7, "api_error: overloaded"), 8, 1, "api_error: overloaded")}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	m := time.Minute
	want := []time.Duration{m, 2 * m, 4 * m, 8 * m, 16 * m, trial.LongestPause, trial.LongestPause, m}
	if !slices.Equal(f.paused, want) || sum.ResendWait != 30*m+31*m+31*m {
		t.Errorf("want pauses %v and their sum, got %v and %v", want, f.paused, sum.ResendWait)
	}
}

func TestRun_shouldTruncateAtTheCapWhileResending(t *testing.T) {
	// setup: every turn ends with an error and costs 1 dollar; the token cap
	// of stage 1 is 3 dollars
	f := &fake{turns: failing(nil, 0, 20, "api_error: overloaded")}
	truncated := func(k int, spent cost.Cost, _ time.Duration, _ int) bool { return spent.Tok >= 3 }

	// execute
	sum, err := f.config(truncated).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || !sum.TruncatedAtError || len(f.messages) != 3 || sum.Resends != 2 || len(f.paused) != 2 {
		t.Errorf("want truncation at the third errored turn without a pause after it, got %+v after %d messages, pauses %v", sum, len(f.messages), f.paused)
	}
}

func TestRun_shouldNotCountResendsAsSendBacks(t *testing.T) {
	// setup: the pilot stops at the second send-back at a stage; between the
	// two failed scorings, three turns end with an error
	f := &fake{failAt: map[int]bool{0: true, 1: true}, turns: failing(nil, 1, 3, "api_error: overloaded")}
	truncated := func(_ int, _ cost.Cost, _ time.Duration, sendBacks int) bool { return sendBacks >= 2 }

	// execute
	sum, err := f.config(truncated).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	counterexample := (&protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}).Message()
	if sum.Outcome != trial.TruncatedAt || sum.TruncatedAtError || sum.SendBacks[1] != 2 || sum.Resends != 3 || len(f.messages) != 5 ||
		f.messages[2] != counterexample || f.messages[4] != counterexample {
		t.Errorf("want the send-back resent 3 times and truncation at the second send-back, got %+v after %q", sum, f.messages)
	}
}

func TestRun_shouldWaitForTheUsageLimitWhileResending(t *testing.T) {
	// setup: an errored turn, then the resent turn stops at the usage limit,
	// then the resumed turn ends with an error, then the turn completes
	reset := time.Unix(1795315800, 0)
	turns := failing(nil, 0, 1, "api_error: overloaded")
	turns[1] = session.Turn{LimitedUntil: &reset}
	turns = failing(turns, 2, 1, "api_error: overloaded")
	f := &fake{turns: turns}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	first := stage.Request(stage.TypeA, 1)
	want := []string{first, first, protocol.Resume, protocol.Resume, stage.Request(stage.TypeA, 2)}
	if !slices.Equal(f.messages[:5], want) {
		t.Errorf("want messages %q, got %q", want, f.messages[:5])
	}
	// The usage-limit wait starts the pauses over: it is not an error.
	if len(f.slept) != 1 || !f.slept[0].Equal(reset) || sum.UsageLimits != 1 || !slices.Equal(f.paused, []time.Duration{time.Minute, time.Minute}) || sum.Resends != 2 {
		t.Errorf("want one wait for the usage limit and two pauses of a minute, got slept %v, paused %v, %+v", f.slept, f.paused, sum)
	}
}

func TestRun_shouldStopWithAHarnessFaultWhenAComponentStoppedBeforeAResend(t *testing.T) {
	// setup: the turn ends with an error because the netguard stopped
	f := &fake{turns: failing(nil, 0, 5, "api_error: connection_failed"), broken: errors.New("env: the netguard container is not running")}

	// execute
	sum, err := f.config(never).Run()

	// assert
	if err == nil || !strings.Contains(err.Error(), "netguard") || len(f.messages) != 1 || sum.Resends != 0 {
		t.Errorf("want a harness fault before any resend, got %v after %d messages, %+v", err, len(f.messages), sum)
	}
}

func TestRun_shouldNotCheckTheComponentsWithoutAnError(t *testing.T) {
	// setup
	f := &fake{}

	// execute
	_, err := f.config(never).Run()

	// assert
	if err != nil || f.checks != 0 || len(f.paused) != 0 {
		t.Errorf("want no check and no pause, got %v, %d checks, pauses %v", err, f.checks, f.paused)
	}
}

func TestRun_shouldTakeTheNextStepFromNextWhenGiven(t *testing.T) {
	// setup: the merged stages of the pilot b (docs/pilot-b-plan.md 8.4) go
	// from 11 to 13 and end after 13; the scoring of the first turn fails
	f := &fake{failAt: map[int]bool{0: true}}
	cfg := f.config(never)
	cfg.FirstStage, cfg.FirstMessage, cfg.LastStage = 11, "opening", 14
	var seen []int
	cfg.Next = func(k int, r protocol.Result) protocol.Step {
		seen = append(seen, k)
		switch {
		case r.Counterexample != nil:
			return protocol.Step{Stage: k, Message: "again"}
		case k == 13:
			return protocol.Step{Stage: k, Done: true}
		}
		return protocol.Step{Stage: k + 2, Message: "pair 13"}
	}

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.messages, []string{"opening", "again", "pair 13"}) || !slices.Equal(seen, []int{11, 11, 13}) {
		t.Errorf("messages %q, stages %v", f.messages, seen)
	}
	if sum.Outcome != trial.Completed || sum.Stage != 13 || len(sum.PerStage) != 2 || sum.SendBacks[11] != 1 {
		t.Errorf("got %+v", sum)
	}
}

func TestRun_shouldCountTheLostTimeTowardTheTimeCapButNotTheTimeCost(t *testing.T) {
	// setup: every turn ends with an error, uses no tokens, and runs a
	// second; the time cap of stage 1 is 3 seconds, which the third turn
	// reaches if the pauses before resending take no time (DR-114, addendum)
	f := &fake{turns: failing(nil, 0, 20, "api_error: invalid_request")}
	cfg := f.config(func(_ int, spent cost.Cost, _ time.Duration, _ int) bool { return spent.Time >= 3*time.Second })
	cfg.Pricing = cost.Model{}
	cfg.TimeLeft = func(int, cost.Cost, time.Duration) time.Duration { return 0 }

	// execute
	sum, err := cfg.Run()

	// assert: stopped at the cap, the stage's time cost still 0 as its
	// lower bound
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || !sum.TruncatedAtError || len(f.messages) != 3 ||
		sum.PerStage[1] != (cost.Cost{}) || sum.ErrorTime != 3*time.Second {
		t.Errorf("want truncation at the third errored turn with no time cost, got %+v after %d messages", sum, len(f.messages))
	}
}

// limitCall is what a trial checked its limits against.
type limitCall struct {
	stage int
	spent time.Duration
	run   time.Duration
}

func TestRun_shouldCheckTheLimitsWithTheLostTimeOfTheStageAndOfTheTrial(t *testing.T) {
	// setup: at stage 1 a turn ends with an error, then one completes; at
	// stage 2 a turn ends with an error, then one completes; each runs a
	// second
	f := &fake{turns: failing(failing(nil, 0, 1, "api_error: overloaded"), 2, 1, "api_error: overloaded")}
	var truncated, left []limitCall
	cfg := f.config(func(k int, spent cost.Cost, run time.Duration, _ int) bool {
		truncated = append(truncated, limitCall{k, spent.Time, run})
		return false
	})
	cfg.LastStage = 2
	cfg.TimeLeft = func(k int, spent cost.Cost, run time.Duration) time.Duration {
		left = append(left, limitCall{k, spent.Time, run})
		return time.Hour
	}

	// execute
	sum, err := cfg.Run()

	// assert: the lost time of stage 1 counts toward the run time at stage
	// 2, not toward the stage's cost; the recorded costs leave it out
	if err != nil {
		t.Fatal(err)
	}
	// (each pause, a minute, counts toward the run time but not toward the
	// stage's time, DR-115; the limits are also checked and the time left
	// asked around it)
	s, m := time.Second, time.Minute
	wantTruncated := []limitCall{{1, s, s}, {1, s, s + m}, {1, 2 * s, 2*s + m}, {2, s, 3*s + m}, {2, s, 3*s + 2*m}, {2, 2 * s, 4*s + 2*m}}
	wantLeft := []limitCall{{1, 0, 0}, {1, s, s}, {1, s, s + m}, {2, 0, 2*s + m}, {2, s, 3*s + m}, {2, s, 3*s + 2*m}}
	if !slices.Equal(truncated, wantTruncated) || !slices.Equal(left, wantLeft) {
		t.Errorf("want checks %v and time left asked with %v, got %v and %v", wantTruncated, wantLeft, truncated, left)
	}
	if sum.PerStage[1].Time != s || sum.PerStage[2].Time != s || sum.ErrorTime != 2*s {
		t.Errorf("want a second of time cost at each stage and 2 seconds lost, got %+v", sum)
	}
}

func TestRun_shouldCheckTheLimitsAfterASendBackWithTheLostTime(t *testing.T) {
	// setup: a turn ends with an error, then the scoring of the next fails;
	// the trial stops when the stage's time with the lost time reaches 2
	// seconds, which only the check after the send-back sees
	f := &fake{failAt: map[int]bool{0: true}, turns: failing(nil, 0, 1, "api_error: overloaded")}
	var calls int
	cfg := f.config(func(_ int, spent cost.Cost, _ time.Duration, sendBacks int) bool {
		calls++
		return sendBacks == 1 && spent.Time >= 2*time.Second
	})

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || sum.TruncatedAtError || len(f.messages) != 2 || sum.PerStage[1].Time != time.Second {
		t.Errorf("want truncation after the send-back with a second of time cost, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldCountThePausesBeforeResendsTowardTheRunTimeButNotTheStage(t *testing.T) {
	// setup: two turns end with an error, then one completes; each runs a
	// second, and the pauses are a minute and two (G88, DR-115)
	f := &fake{turns: failing(nil, 0, 2, "api_error: invalid_request")}
	var left []limitCall
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.TimeLeft = func(k int, spent cost.Cost, run time.Duration) time.Duration {
		left = append(left, limitCall{k, spent.Time, run})
		return time.Hour
	}

	// execute
	sum, err := cfg.Run()

	// assert: the pauses count toward the run time (the pilot's and the
	// calibration's run-time limits), not toward the stage's time or the
	// time cost
	if err != nil {
		t.Fatal(err)
	}
	// (the time left is also asked before each pause)
	s, m := time.Second, time.Minute
	want := []limitCall{{1, 0, 0}, {1, s, s}, {1, s, s + m}, {1, 2 * s, 2*s + m}, {1, 2 * s, 2*s + 3*m}}
	if !slices.Equal(left, want) {
		t.Errorf("want time left asked with %v, got %v", want, left)
	}
	if sum.PerStage[1].Time != s || sum.ResendWait != 3*m {
		t.Errorf("want a second of time cost and 3 minutes of pauses, got %+v", sum)
	}
}

func TestRun_shouldSendNoTurnOnceTheTrialsHaveEnded(t *testing.T) {
	// setup: the trials end (2026-12-18 0:00 in the main experiment) while
	// the first turn is scored; it passes stage 1 (DR-120)
	f := &fake{}
	cfg := f.config(never)
	ended := false
	score := cfg.Score
	cfg.Score = func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
		ended = true
		return score(k, scope, n)
	}
	cfg.Ended = func() bool { return ended }

	// execute
	sum, err := cfg.Run()

	// assert: truncated at stage 2 without its turn
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 2 || len(f.messages) != 1 || sum.TruncatedAtError {
		t.Errorf("want truncation at stage 2 after one turn, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldSendTheFirstTurnUnlessTheTrialsHaveEnded(t *testing.T) {
	// setup
	f := &fake{}
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.Ended = func() bool { return false }

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil || sum.Outcome != trial.Completed || len(f.messages) != 1 {
		t.Errorf("want a completed trial, got %+v, %v", sum, err)
	}
}

func TestRun_shouldCountTheTimeThePauseWaitedWhenItEndsEarly(t *testing.T) {
	// setup: two turns end with an error, then one completes; each pause
	// ends after 10 seconds (at the end of the main experiment's waits,
	// G129, or a stop), whatever it was asked for; the wait budget is an
	// hour
	f := &fake{turns: failing(nil, 0, 2, "api_error: overloaded")}
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.WaitBudget = time.Hour
	cfg.Pause = func(d time.Duration) time.Duration {
		f.paused = append(f.paused, d)
		return 10 * time.Second
	}
	var logged []time.Duration
	cfg.Log = func(e trial.Entry) error {
		logged = append(logged, e.ResendWait)
		return nil
	}
	var retryLeft []time.Duration
	turn := cfg.Turn
	cfg.Turn = func(sid, msg string, maxWall time.Duration, maxTok float64, maxRetry time.Duration) (session.Turn, error) {
		retryLeft = append(retryLeft, maxRetry)
		return turn(sid, msg, maxWall, maxTok, maxRetry)
	}

	// execute
	sum, err := cfg.Run()

	// assert: the record and the budget have the 10 seconds waited, not
	// the minutes asked for
	if err != nil {
		t.Fatal(err)
	}
	s := time.Second
	if want := []time.Duration{10 * s, 10 * s, 0}; !slices.Equal(logged, want) {
		t.Errorf("want the turns logged with pauses %v, got %v", want, logged)
	}
	if sum.ResendWait != 20*s {
		t.Errorf("want 20 seconds of pauses, got %v", sum.ResendWait)
	}
	// the budget less the errored turns of a second and the pauses waited
	if want := time.Hour - 2*s - 20*s; retryLeft[2] != want {
		t.Errorf("want %v of the budget left for the last turn, got %v", want, retryLeft[2])
	}
}

func TestRun_shouldShortenThePauseToTheTimeLeftAndStopAfterIt(t *testing.T) {
	// setup: every turn ends with an error after a second; the run-time
	// limit is 2 minutes, so the second pause (2 minutes) would pass it
	f := &fake{turns: failing(nil, 0, 20, "api_error: invalid_request")}
	limit := 2 * time.Minute
	cfg := f.config(func(_ int, _ cost.Cost, run time.Duration, _ int) bool { return run >= limit })
	cfg.TimeLeft = func(_ int, _ cost.Cost, run time.Duration) time.Duration { return max(limit-run, time.Second) }

	// execute
	sum, err := cfg.Run()

	// assert: a minute, then the 58 seconds left; the trial stops after the
	// pause as a truncation while resending, without sending the turn again
	if err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Minute, 58 * time.Second}; !slices.Equal(f.paused, want) {
		t.Errorf("want pauses %v, got %v", want, f.paused)
	}
	if sum.Outcome != trial.TruncatedAt || !sum.TruncatedAtError || len(f.messages) != 2 || sum.Resends != 1 || sum.ErrorTime+sum.ResendWait != limit {
		t.Errorf("want truncation at the limit after the second pause, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldStopWhenThePausesUseUpTheWaitBudget(t *testing.T) {
	// setup: every turn ends with an error after a second; the wait budget
	// is 2 minutes, so the second pause (2 minutes) would pass it (DR-115).
	// The errored turns count toward the budget too (DR-116, decision 1).
	f := &fake{turns: failing(nil, 0, 20, "api_error: invalid_request")}
	cfg := f.config(never)
	cfg.WaitBudget = 2 * time.Minute

	// execute
	sum, err := cfg.Run()

	// assert: a minute, then the 58 seconds left of the budget after the
	// two errored turns; the trial stops after the pause at the stage it is
	// at, as a truncation while resending
	if err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Minute, 58 * time.Second}; !slices.Equal(f.paused, want) {
		t.Errorf("want pauses %v, got %v", want, f.paused)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || !sum.TruncatedAtError || len(f.messages) != 2 || sum.Resends != 1 || sum.ErrorTime+sum.ResendWait != 2*time.Minute {
		t.Errorf("want truncation at stage 1 once the budget is used up, got %+v after %d messages", sum, len(f.messages))
	}
}

func TestRun_shouldSpendTheWaitBudgetOverTheWholeTrial(t *testing.T) {
	// setup: a turn at stage 1 ends with an error (a minute of pause), then
	// the stage passes; at stage 2 every turn ends with an error; the
	// budget is 2 minutes
	f := &fake{turns: failing(failing(nil, 0, 1, "api_error: overloaded"), 2, 20, "api_error: overloaded")}
	cfg := f.config(never)
	cfg.WaitBudget = 2 * time.Minute

	// execute
	sum, err := cfg.Run()

	// assert: at stage 2 only what is left is paused: the budget less the
	// pause and the two errored turns of a second (DR-116, decision 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Minute, 58 * time.Second}; !slices.Equal(f.paused, want) {
		t.Errorf("want pauses %v, got %v", want, f.paused)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 2 || !sum.TruncatedAtError {
		t.Errorf("want truncation at stage 2, got %+v", sum)
	}
}

func TestRun_shouldNotShortenThePauseToTheStagesTimeLeftWithAWaitBudget(t *testing.T) {
	// setup: two turns end with an error, then one completes; the stage has
	// a second left, but the pauses do not count toward it (DR-115)
	f := &fake{turns: failing(nil, 0, 2, "api_error: overloaded")}
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.WaitBudget = time.Hour
	cfg.TimeLeft = func(int, cost.Cost, time.Duration) time.Duration { return time.Second }

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Minute, 2 * time.Minute}; !slices.Equal(f.paused, want) || sum.Outcome != trial.Completed {
		t.Errorf("want pauses %v and a completed trial, got %v and %+v", want, f.paused, sum)
	}
}

func TestRun_shouldPassNoRetryBudgetWithoutAWaitBudget(t *testing.T) {
	// setup: the pilot's retries count toward the run time, as the rest
	// of the turn does (G115); the first turn ends with an error
	f := &fake{turns: map[int]session.Turn{0: {Error: "api_error: overloaded"}}}
	cfg := f.config(never)
	cfg.LastStage = 1

	// execute
	if _, err := cfg.Run(); err != nil {
		t.Fatal(err)
	}

	// assert: none, also after the errored turn and its pause
	if want := []time.Duration{0, 0}; !slices.Equal(f.retries, want) {
		t.Errorf("want no retry budget, got %v", f.retries)
	}
}

func TestRun_shouldPassWhatIsLeftOfTheWaitBudgetAsTheRetryBudget(t *testing.T) {
	// setup: the first turn ends with an error after a second and is
	// paused a minute; the second has 10 seconds of Claude Code's retries
	f := &fake{turns: map[int]session.Turn{0: {Error: "api_error: overloaded"}, 1: {Completed: true, Wall: time.Minute, RetryWait: 10 * time.Second}}}
	cfg := f.config(never)
	cfg.LastStage = 2
	cfg.WaitBudget = time.Hour

	// execute
	sum, err := cfg.Run()

	// assert: the budget less the errored turn, the pause, and the retries
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Hour, time.Hour - time.Second - time.Minute, time.Hour - time.Second - time.Minute - 10*time.Second}
	if !slices.Equal(f.retries, want) {
		t.Errorf("want retry budgets %v, got %v", want, f.retries)
	}
	if sum.RetryTime != 10*time.Second {
		t.Errorf("want 10 seconds of retries, got %v", sum.RetryTime)
	}
}

func TestRun_shouldLeaveTheRetriesOutOfTheStagesTimeWithAWaitBudget(t *testing.T) {
	// setup: a turn of a minute, 50 seconds of which are Claude Code's
	// retries; the stage's time cap is 30 seconds (DR-116, decision 1; G115)
	f := &fake{turns: map[int]session.Turn{0: {Completed: true, Wall: time.Minute, RetryWait: 50 * time.Second}}}
	var checked []time.Duration
	cfg := f.config(func(_ int, spent cost.Cost, _ time.Duration, _ int) bool {
		checked = append(checked, spent.Time)
		return spent.Time >= 30*time.Second
	})
	cfg.TimeLeft = func(_ int, spent cost.Cost, _ time.Duration) time.Duration {
		return max(30*time.Second-spent.Time, time.Second)
	}
	cfg.LastStage = 2
	cfg.WaitBudget = time.Hour

	// execute
	sum, err := cfg.Run()

	// assert: the stage is checked with 10 seconds and is not truncated;
	// the time cost leaves the retries out too (DR-117, decision 2)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.Completed || checked[0] != 10*time.Second {
		t.Errorf("want stage 1 checked with 10 seconds and the trial completed, got %v and %+v", checked, sum)
	}
	if sum.PerStage[1].Time != 10*time.Second || sum.RetryTime != 50*time.Second {
		t.Errorf("want a time cost of 10 seconds and 50 seconds of retries, got %v and %v", sum.PerStage[1].Time, sum.RetryTime)
	}
}

func TestRun_shouldCountTheRetriesTowardTheRunTimeButNotTheTimeCostWithoutAWaitBudget(t *testing.T) {
	// setup: as above, in the pilot: the retries are left out of the time
	// cost, which the caps are computed from (DR-117, decision 2), and the
	// run time bounds them
	f := &fake{turns: map[int]session.Turn{0: {Completed: true, Wall: time.Minute, RetryWait: 50 * time.Second}}}
	var checked, ran []time.Duration
	cfg := f.config(func(_ int, spent cost.Cost, run time.Duration, _ int) bool {
		checked = append(checked, spent.Time)
		ran = append(ran, run)
		return false
	})
	cfg.LastStage = 1

	// execute
	sum, err := cfg.Run()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if checked[0] != 10*time.Second || ran[0] != time.Minute {
		t.Errorf("want stage 1 checked with 10 seconds and a run time of a minute, got %v and %v", checked, ran)
	}
	if sum.PerStage[1].Time != 10*time.Second || sum.RetryTime != 50*time.Second {
		t.Errorf("want a time cost of 10 seconds and 50 seconds of retries, got %v and %v", sum.PerStage[1].Time, sum.RetryTime)
	}
}

func TestRun_shouldTruncateWhenTheRetriesUseUpTheWaitBudget(t *testing.T) {
	// setup: the turn was stopped once its retries reached the retry
	// budget, all that was left of the wait budget
	f := &fake{turns: map[int]session.Turn{0: {Stopped: true, RetryCapped: true, Wall: 2 * time.Minute, RetryWait: time.Minute}}}
	cfg := f.config(never)
	cfg.WaitBudget = time.Minute

	// execute
	sum, err := cfg.Run()

	// assert: truncated at the stage, while waiting on the API, without
	// scoring the turn
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || !sum.TruncatedAtError || f.scorings != 0 || len(f.messages) != 1 {
		t.Errorf("want truncation at stage 1 after one turn, got %+v after %d messages and %d scorings", sum, len(f.messages), f.scorings)
	}
}

func TestRun_shouldNameTheTimeLimitForATurnStoppedThereAfterTheRetriesUsedUpTheWaitBudget(t *testing.T) {
	// setup: the harness stopped the turn at its time limit, and its
	// retries used up the wait budget too
	f := &fake{turns: map[int]session.Turn{0: {Stopped: true, Wall: 2 * time.Minute, RetryWait: time.Minute}}}
	cfg := f.config(never)
	cfg.WaitBudget = time.Minute

	// execute
	sum, err := cfg.Run()

	// assert: truncated at the stage as a turn stopped at the time limit,
	// not while waiting on the API (G125)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != 1 || sum.TruncatedAtError || f.scorings != 0 || len(f.messages) != 1 {
		t.Errorf("want truncation at stage 1 at the time limit, got %+v after %d messages and %d scorings", sum, len(f.messages), f.scorings)
	}
}

func TestRun_shouldNotCountTheRetriesOfAnErroredTurnTwice(t *testing.T) {
	// setup: a turn ends with an error after a minute, 50 seconds of which
	// were retries; all of its minute is already lost (DR-093)
	f := &fake{turns: map[int]session.Turn{0: {Error: "api_error: overloaded", Wall: time.Minute, RetryWait: 50 * time.Second}}}
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.WaitBudget = time.Hour

	// execute
	sum, err := cfg.Run()

	// assert: the pause is a minute, and the budget left for the next
	// turn is less the lost minute and the pause only
	if err != nil {
		t.Fatal(err)
	}
	if sum.RetryTime != 0 || f.retries[1] != time.Hour-2*time.Minute {
		t.Errorf("want no retry time apart from the lost time and %v left, got %v and %v", time.Hour-2*time.Minute, sum.RetryTime, f.retries)
	}
}

func TestRun_shouldPriceATieredModelsTurnCallByCall(t *testing.T) {
	// setup: a call over 5 prompt tokens pays 10 times the price; the turn's
	// two calls of 5 and 6 input tokens sum to 11, which a turn's sum would
	// price at the higher card
	f := &fake{turns: map[int]session.Turn{0: {Completed: true, Calls: []cost.Tokens{{Input: 5}, {Input: 6}}}}}
	cfg := f.config(never)
	cfg.LastStage = 1
	cfg.Pricing = cost.Model{Prices: cost.Prices{Input: 1}, Long: cost.Prices{Input: 10}, LongOver: 5}
	var tok []float64
	cfg.Log = func(e trial.Entry) error {
		tok = append(tok, e.Cost.Tok)
		return nil
	}

	// execute
	if _, err := cfg.Run(); err != nil {
		t.Fatal(err)
	}

	// assert
	if want := (5*1 + 6*10) / 1e6; len(tok) == 0 || math.Abs(tok[0]-want) > 1e-15 {
		t.Errorf("want the first turn at %v, got %v", want, tok)
	}
}
