package main

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// slowError and fastError are how long a turn of the fake Claude Code runs
// before it ends with an error: an error after the API retries, and one the
// API refuses at once.
const (
	slowError = time.Minute
	fastError = time.Second
)

// maxErroredTurns is how many turns the fake Claude Code ends with an error
// before it gives up on the trial ever stopping.
const maxErroredTurns = 100_000

// resendForever runs a trial of the run from stage first to last against a
// fake Claude Code whose every turn ends with an error after the duration
// without using any token, so that only the time of the turns and of the
// pauses before resending them can stop it (DR-114, addendum; DR-115). The
// clock is fake: the trial goes on the wall-clock time of the turns and of
// the pauses, which it returns.
func resendForever(t *testing.T, r *run, first, last int, errorAfter time.Duration) (trial.Summary, time.Duration) {
	t.Helper()
	turns := 0
	var clock time.Duration
	cfg := trial.Config{
		Type: stage.TypeA, Pricing: cost.Model{Prices: cost.Opus55},
		Turn: func(_, _ string, maxWall time.Duration, _ float64, _ time.Duration) (session.Turn, error) {
			turns++
			if turns > maxErroredTurns {
				return session.Turn{}, errors.New("the trial did not stop")
			}
			wall := min(errorAfter, maxWall)
			clock += wall
			return session.Turn{SessionID: "s", Error: "api_error: invalid_request", Wall: wall}, nil
		},
		Score: func(int, protocol.Scope, int) (protocol.Result, error) {
			t.Fatal("no turn completes, so none is scored")
			return protocol.Result{}, nil
		},
		HookTime:     func() time.Duration { return 0 },
		Sleep:        func(time.Time) {},
		Pause:        func(d time.Duration) time.Duration { clock += d; return d },
		Check:        func() error { return nil },
		Truncated:    r.truncated,
		TimeLeft:     r.timeLeft,
		TokLeft:      r.tokLeft,
		WaitBudget:   r.waitBudget(),
		FirstStage:   first,
		FirstMessage: "request",
		LastStage:    last,
		Scope:        protocol.ScopeOf,
		Log:          func(trial.Entry) error { return nil },
	}
	sum, err := cfg.Run()
	if err != nil {
		t.Fatalf("after %d turns: %v", turns, err)
	}
	if sum.Outcome != trial.TruncatedAt || sum.Stage != first || !sum.TruncatedAtError {
		t.Errorf("want a truncation at stage %d while resending, got %+v", first, sum)
	}
	if sum.PerStage[first].Time != 0 {
		t.Errorf("want no time cost at the truncated stage, got %v", sum.PerStage[first].Time)
	}
	return sum, clock
}

func TestResend_shouldStopAtTheRunTimeLimitOfEachPhaseWithoutCostCaps(t *testing.T) {
	noStop := filepath.Join(t.TempDir(), "stop")
	for _, c := range []struct {
		name        string
		r           func() *run
		first, last int
		limit       time.Duration
	}{
		{"pilot", func() *run { return &run{phase: "pilot"} }, stage.FirstJSDoc, 5, 8 * time.Hour},
		{"calibration", func() *run { return &run{phase: "calibration"} }, stage.FirstJSDoc, stage.Count, 72 * time.Hour},
		{"pilot b", func() *run { return &run{phase: "pilot-b"} }, 13, 20, 8 * time.Hour},
		// The stage-42 measurement: the pilot's limits scaled by 3, with a
		// stop file that never appears (docs/stage42-measurement-plan.md).
		{"stage 42", func() *run { return &run{phase: "pilot-b", limitScale: 3, stopFile: noStop} }, stage.Mode, stage.Mode, 24 * time.Hour},
	} {
		for _, errorAfter := range []time.Duration{slowError, fastError} {
			t.Run(fmt.Sprintf("%s, errors after %v", c.name, errorAfter), func(t *testing.T) {
				// execute
				sum, clock := resendForever(t, c.r(), c.first, c.last, errorAfter)

				// assert: it stops once the turns and the pauses reach the
				// limit on the wall clock, the last turn cut at the limit
				// or run for the shortest time left after a pause
				if clock < c.limit || clock > c.limit+time.Second || sum.ErrorTime+sum.ResendWait != clock {
					t.Errorf("want to stop at %v on the wall clock, got %v (%v lost, %v paused)", c.limit, clock, sum.ErrorTime, sum.ResendWait)
				}
			})
		}
	}
}

func TestResend_shouldStopAnErrorThatNeverRecoversInTheMainExperimentOnceTheWaitBudgetIsUsedUp(t *testing.T) {
	// setup: c^time = 10 minutes at every stage, 10 minutes at stage 1, so
	// B^time_k is 50 minutes, 100 at a milestone and 300 at the stage of
	// the modes; the wait budget is their sum over the 43 stages. The turns
	// that end with an error and the pauses both count toward the budget,
	// not toward the stage's time cap (DR-116, decision 1).
	caps := &cost.Caps{Tok: cost.Extrapolation{Intercept: 0}, Time: cost.Extrapolation{Intercept: math.Log(600)},
		Stage1: cost.Cost{Tok: 1, Time: 10 * time.Minute}}
	budget := caps.WaitBudget()
	for _, k := range []int{stage.FirstJSDoc, 4, stage.Mode} {
		for _, errorAfter := range []time.Duration{slowError, fastError} {
			t.Run(fmt.Sprintf("stage %d, errors after %v", k, errorAfter), func(t *testing.T) {
				r := &run{phase: "main", caps: caps}

				// execute
				sum, clock := resendForever(t, r, k, stage.Count, errorAfter)

				// assert: it stops once the turns and the pauses use up the
				// budget, long after the turns alone would reach the
				// stage's time cap, the last turn at most overrunning it
				if sum.ErrorTime+sum.ResendWait != clock {
					t.Errorf("want the clock to be the turns and the pauses, got %v, %v and %v", clock, sum.ErrorTime, sum.ResendWait)
				}
				if clock < budget || clock > budget+errorAfter {
					t.Errorf("want to stop once the turns and the pauses use up the budget %v, got %v lost and %v paused", budget, sum.ErrorTime, sum.ResendWait)
				}
				// The turns of a minute alone would reach the cap of 50
				// minutes, though not the cap of 300 at the stage of the
				// modes within the budget.
				if errorAfter == slowError && k != stage.Mode && sum.ErrorTime <= caps.TimeCap(k) {
					t.Errorf("want the turns not to stop at the stage's time cap %v, got %v lost", caps.TimeCap(k), sum.ErrorTime)
				}
			})
		}
	}
}

func TestResend_shouldNotTruncateAnEarlyStageOfTheMainExperimentForAnErrorOfSeveralMinutes(t *testing.T) {
	// setup: B^time_1 is 5 minutes. The first turn ends with an error after
	// 4 minutes (Claude Code retried the API inside it), and the turn sent
	// again completes after 3 minutes. With the errored turn in the stage's
	// time, the stage would reach its cap of 5 minutes (DR-116, decision 1).
	caps := &cost.Caps{Tok: cost.Extrapolation{Intercept: 0}, Time: cost.Extrapolation{Intercept: math.Log(60)},
		Stage1: cost.Cost{Tok: 1, Time: time.Minute}}
	r := &run{phase: "main", caps: caps}
	turns := 0
	cfg := trial.Config{
		Type: stage.TypeA, Pricing: cost.Model{Prices: cost.Opus55},
		Turn: func(_, _ string, maxWall time.Duration, _ float64, _ time.Duration) (session.Turn, error) {
			turns++
			if turns == 1 {
				return session.Turn{SessionID: "s", Error: "api_error: overloaded", Wall: min(4*time.Minute, maxWall)}, nil
			}
			return session.Turn{SessionID: "s", Completed: true, Wall: min(3*time.Minute, maxWall)}, nil
		},
		Score:        func(int, protocol.Scope, int) (protocol.Result, error) { return protocol.Result{}, nil },
		HookTime:     func() time.Duration { return 0 },
		Sleep:        func(time.Time) {},
		Pause:        func(d time.Duration) time.Duration { return d },
		Check:        func() error { return nil },
		Truncated:    r.truncated,
		TimeLeft:     r.timeLeft,
		TokLeft:      r.tokLeft,
		WaitBudget:   r.waitBudget(),
		FirstStage:   stage.FirstJSDoc,
		FirstMessage: "request",
		LastStage:    stage.FirstJSDoc,
		Scope:        protocol.ScopeOf,
		Log:          func(trial.Entry) error { return nil },
	}

	// execute
	sum, err := cfg.Run()

	// assert: stage 1 passes, its time cost the completed turn only
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.Completed || sum.ErrorTime != 4*time.Minute || sum.PerStage[stage.FirstJSDoc].Time != 3*time.Minute {
		t.Errorf("want stage 1 to pass after the errored turn of 4 minutes, got %+v", sum)
	}
}

func TestResend_shouldNotTruncateAnEarlyStageOfTheMainExperimentForAShortOutage(t *testing.T) {
	// setup: B^time_1 is 5 minutes; every turn ends with an error after a
	// second for the first 30 minutes on the clock (an outage), then the
	// turn completes and the stage passes. The pauses of the outage (1, 2,
	// 4, 8 and 16 minutes) are far longer than the stage's cap (DR-115).
	caps := &cost.Caps{Tok: cost.Extrapolation{Intercept: 0}, Time: cost.Extrapolation{Intercept: math.Log(60)},
		Stage1: cost.Cost{Tok: 1, Time: time.Minute}}
	r := &run{phase: "main", caps: caps}
	var clock time.Duration
	outage := 30 * time.Minute
	cfg := trial.Config{
		Type: stage.TypeA, Pricing: cost.Model{Prices: cost.Opus55},
		Turn: func(_, _ string, maxWall time.Duration, _ float64, _ time.Duration) (session.Turn, error) {
			if clock < outage {
				clock += fastError
				return session.Turn{SessionID: "s", Error: "api_error: overloaded", Wall: fastError}, nil
			}
			clock += time.Minute
			return session.Turn{SessionID: "s", Completed: true, Wall: time.Minute}, nil
		},
		Score:        func(int, protocol.Scope, int) (protocol.Result, error) { return protocol.Result{}, nil },
		HookTime:     func() time.Duration { return 0 },
		Sleep:        func(time.Time) {},
		Pause:        func(d time.Duration) time.Duration { clock += d; return d },
		Check:        func() error { return nil },
		Truncated:    r.truncated,
		TimeLeft:     r.timeLeft,
		TokLeft:      r.tokLeft,
		WaitBudget:   r.waitBudget(),
		FirstStage:   stage.FirstJSDoc,
		FirstMessage: "request",
		LastStage:    stage.FirstJSDoc,
		Scope:        protocol.ScopeOf,
		Log:          func(trial.Entry) error { return nil },
	}

	// execute
	sum, err := cfg.Run()

	// assert: stage 1 passes after the outage, with its pauses
	if err != nil {
		t.Fatal(err)
	}
	if sum.Outcome != trial.Completed || sum.Resends == 0 || sum.ResendWait < 30*time.Minute {
		t.Errorf("want stage 1 to pass after half an hour of pauses, got %+v", sum)
	}
}
