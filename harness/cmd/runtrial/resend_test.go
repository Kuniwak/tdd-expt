package main

import (
	"errors"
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

// erroredTurn is how long a turn of the fake Claude Code runs before it
// ends with an error.
const erroredTurn = time.Minute

// maxErroredTurns is how many turns the fake Claude Code ends with an error
// before it gives up on the trial ever stopping.
const maxErroredTurns = 100_000

// resendForever runs a trial of the run from stage first to last against a
// fake Claude Code whose every turn ends with an error without using any
// token, as when the API refuses the request, so that only the time of the
// turns can stop it (DR-114, addendum).
func resendForever(t *testing.T, r *run, first, last int) trial.Summary {
	t.Helper()
	turns := 0
	cfg := trial.Config{
		Type: stage.TypeA, Prices: cost.Opus55,
		Turn: func(_, _ string, maxWall time.Duration, _ float64) (session.Turn, error) {
			turns++
			if turns > maxErroredTurns {
				return session.Turn{}, errors.New("the trial did not stop")
			}
			return session.Turn{SessionID: "s", Error: "api_error: invalid_request", Wall: min(erroredTurn, maxWall)}, nil
		},
		Score: func(int, protocol.Scope, int) (protocol.Result, error) {
			t.Fatal("no turn completes, so none is scored")
			return protocol.Result{}, nil
		},
		HookTime:     func() time.Duration { return 0 },
		Sleep:        func(time.Time) {},
		Pause:        func(time.Duration) {},
		Check:        func() error { return nil },
		Truncated:    r.truncated,
		TimeLeft:     r.timeLeft,
		TokLeft:      r.tokLeft,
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
	return sum
}

func TestResend_shouldStopAtTheRunTimeLimitOfEachPhaseWithoutCostCaps(t *testing.T) {
	noStop := filepath.Join(t.TempDir(), "stop")
	for _, c := range []struct {
		name        string
		r           *run
		first, last int
		limit       time.Duration
	}{
		{"pilot", &run{phase: "pilot"}, stage.FirstJSDoc, 5, 8 * time.Hour},
		{"calibration", &run{phase: "calibration"}, stage.FirstJSDoc, stage.Count, 72 * time.Hour},
		{"pilot b", &run{phase: "pilot-b"}, 13, 20, 8 * time.Hour},
		// The stage-42 measurement: the pilot's limits scaled by 3, with a
		// stop file that never appears (docs/stage42-measurement-plan.md).
		{"stage 42", &run{phase: "pilot-b", limitScale: 3, stopFile: noStop}, stage.Mode, stage.Mode, 24 * time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			// execute
			sum := resendForever(t, c.r, c.first, c.last)

			// assert: it stops once the lost time reaches the limit, and
			// the last turn is cut at the limit
			if sum.ErrorTime != c.limit {
				t.Errorf("want to stop with %v lost, got %v", c.limit, sum.ErrorTime)
			}
		})
	}
}

func TestResend_shouldStopAtTheTimeCapInTheMainExperiment(t *testing.T) {
	// setup: c^time = 10 minutes at every stage, 10 minutes at stage 1
	caps := &cost.Caps{Tok: cost.Extrapolation{Intercept: 0}, Time: cost.Extrapolation{Intercept: math.Log(600)},
		Stage1: cost.Cost{Tok: 1, Time: 10 * time.Minute}}
	for _, k := range []int{stage.FirstJSDoc, 4, stage.Mode} {
		r := &run{phase: "main", caps: caps}

		// execute
		sum := resendForever(t, r, k, stage.Count)

		// assert
		if sum.ErrorTime != caps.TimeCap(k) {
			t.Errorf("stage %d: want to stop with the time cap %v lost, got %v", k, caps.TimeCap(k), sum.ErrorTime)
		}
	}
}
