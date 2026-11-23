package trial_test

import (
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
	turns    map[int]session.Turn // by message index; default completed
	failAt   map[int]bool         // scoring index -> counterexample
	scorings int
	slept    []time.Time
}

func (f *fake) config(truncated trial.Truncated) trial.Config {
	return trial.Config{
		Type:   stage.TypeA,
		Prices: cost.Prices{Input: 1e6},
		Turn: func(sid, msg string, _ time.Duration, maxTok float64) (session.Turn, error) {
			i := len(f.messages)
			f.messages = append(f.messages, msg)
			f.maxToks = append(f.maxToks, maxTok)
			t, ok := f.turns[i]
			if !ok {
				t = session.Turn{Completed: true}
			}
			t.SessionID = "s"
			t.Tokens = map[string]cost.Tokens{"m": {Input: 1}}
			t.Wall = time.Second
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
		HookTime:     func() time.Duration { return 0 },
		Sleep:        func(until time.Time) { f.slept = append(f.slept, until) },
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

func TestRun_shouldFailAfterThreeResends(t *testing.T) {
	// setup: every turn ends with an error.
	turns := map[int]session.Turn{}
	for i := 0; i < 10; i++ {
		turns[i] = session.Turn{Error: "api_error: connection_failed"}
	}
	f := &fake{turns: turns}

	// execute
	_, err := f.config(never).Run()

	// assert
	if err == nil || len(f.messages) != 4 {
		t.Errorf("want a harness fault after the request and 3 resends, got %v after %d messages", err, len(f.messages))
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

func TestUnrecoveredKind_shouldGiveTheErrorOfATurnThatResendingDidNotRecover(t *testing.T) {
	// setup: every turn ends with the same error; the harness fault is
	// written into summary.json, possibly wrapped (DR-093: report the count
	// per kind of error)
	turns := map[int]session.Turn{}
	for i := 0; i < 10; i++ {
		turns[i] = session.Turn{Error: "api_error: overloaded"}
	}
	_, err := (&fake{turns: turns}).config(never).Run()

	// execute
	kind, ok := trial.UnrecoveredKind("run: " + err.Error())

	// assert
	if !ok || kind != "api_error: overloaded" {
		t.Errorf("got %q, %v from %v", kind, ok, err)
	}
}

func TestUnrecoveredKind_shouldNameAnErrorWithoutAReasonUnknown(t *testing.T) {
	// setup: a turn that ended without completing and without an error text
	turns := map[int]session.Turn{}
	for i := 0; i < 10; i++ {
		turns[i] = session.Turn{}
	}
	_, err := (&fake{turns: turns}).config(never).Run()

	// execute
	kind, ok := trial.UnrecoveredKind(err.Error())

	// assert
	if !ok || kind != "unknown" {
		t.Errorf("got %q, %v from %v", kind, ok, err)
	}
}

func TestUnrecoveredKind_shouldNotTakeOtherFaults(t *testing.T) {
	for _, msg := range []string{"", "session: no session id in the transcript (exit: 1)", "scorer: worker died"} {
		if kind, ok := trial.UnrecoveredKind(msg); ok {
			t.Errorf("%q: got %q", msg, kind)
		}
	}
}

func TestUnrecoveredKind_shouldKeepAReasonOverSeveralLines(t *testing.T) {
	// setup: an API error message may span lines
	turns := map[int]session.Turn{}
	for i := 0; i < 10; i++ {
		turns[i] = session.Turn{Error: "api_error: overloaded\nretry later"}
	}
	_, err := (&fake{turns: turns}).config(never).Run()

	// execute
	kind, ok := trial.UnrecoveredKind(err.Error())

	// assert
	if !ok || kind != "api_error: overloaded\nretry later" {
		t.Errorf("got %q, %v", kind, ok)
	}
}
