package cost_test

import (
	"maps"
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestTokens_Cost(t *testing.T) {
	// setup
	tokens := cost.Tokens{Input: 4, Output: 90, CacheRead: 37602, CacheWrite1h: 14241}

	// execute: a turn observed with Claude Code, which reported $0.1232644.
	got := tokens.Cost(cost.Opus55)

	// assert
	if want := 0.1232644; math.Abs(got-want) > 1e-12 {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestTokens_Cost_shouldPriceEveryKindOfToken(t *testing.T) {
	// setup: a million tokens of each kind
	tokens := cost.Tokens{Input: 1e6, Output: 1e6, CacheRead: 1e6, CacheWrite5m: 1e6, CacheWrite1h: 1e6}

	// execute
	got := tokens.Cost(cost.Opus55)

	// assert: 4 + 20 + 0.2 + 5 + 8 dollars
	if want := 37.2; math.Abs(got-want) > 1e-9 {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestTurnTime_Cost(t *testing.T) {
	// setup
	turn := cost.TurnTime{Wall: 10 * time.Minute, UsageLimitWait: 3 * time.Minute, Hooks: 30 * time.Second}

	// execute
	got := turn.Cost()

	// assert
	if want := 6*time.Minute + 30*time.Second; got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestTurnTime_Cost_shouldLeaveOutATurnThatEndedWithAnError(t *testing.T) {
	// setup: the turn's time is lost to the environment (DR-114)
	turn := cost.TurnTime{Wall: 10 * time.Minute, Hooks: 30 * time.Second, EndedWithError: true}

	// execute
	got, lost := turn.Cost(), turn.Lost()

	// assert
	if got != 0 || lost != 9*time.Minute+30*time.Second {
		t.Errorf("want no time cost and 9m30s lost, got %v and %v", got, lost)
	}
}

func TestTurnTime_Lost_shouldBeZeroForATurnWithoutAnError(t *testing.T) {
	// setup
	turn := cost.TurnTime{Wall: 10 * time.Minute, Hooks: 30 * time.Second}

	// execute
	got := turn.Lost()

	// assert
	if got != 0 {
		t.Errorf("want 0, got %v", got)
	}
}

func TestTurnTime_Cost_shouldLeaveOutTheAPIRetries(t *testing.T) {
	// setup: Claude Code retried API calls for 2 minutes of the turn,
	// which is lost to the environment (DR-117, decision 2)
	turn := cost.TurnTime{Wall: 10 * time.Minute, Hooks: 30 * time.Second, Retry: 2 * time.Minute}

	// execute
	got := turn.Cost()

	// assert
	if want := 7*time.Minute + 30*time.Second; got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestTurnTime_Lost_shouldKeepTheRetriesOfATurnThatEndedWithAnError(t *testing.T) {
	// setup: the whole turn is lost, its retries included (DR-114)
	turn := cost.TurnTime{Wall: 10 * time.Minute, Hooks: 30 * time.Second, Retry: 2 * time.Minute, EndedWithError: true}

	// execute
	got, lost := turn.Cost(), turn.Lost()

	// assert
	if got != 0 || lost != 9*time.Minute+30*time.Second {
		t.Errorf("want no time cost and 9m30s lost, got %v and %v", got, lost)
	}
}

func TestPerStage_shouldSumTurnsOfEachStage(t *testing.T) {
	// setup
	turns := []cost.Turn{
		{Stage: 1, Cost: cost.Cost{Tok: 1, Time: time.Minute}},
		{Stage: 2, Cost: cost.Cost{Tok: 2, Time: 2 * time.Minute}},
		{Stage: 2, Cost: cost.Cost{Tok: 3, Time: 3 * time.Minute}},
	}

	// execute
	got := cost.PerStage(turns)

	// assert
	want := map[int]cost.Cost{
		1: {Tok: 1, Time: time.Minute},
		2: {Tok: 5, Time: 5 * time.Minute},
	}
	if !maps.Equal(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestFit_Cap(t *testing.T) {
	testCases := map[string]struct {
		medians map[int]float64
		k       int
		want    float64
	}{
		"ordinary stage caps at five times the extrapolation": {
			medians: map[int]float64{2: 4, 3: 6, 4: 8},
			k:       10,
			want:    5 * 20,
		},
		"milestone caps at ten times the extrapolation": {
			medians: map[int]float64{2: 4, 3: 6, 4: 8},
			k:       19,
			want:    10 * 38,
		},
		"negative slope is replaced by zero": {
			medians: map[int]float64{2: 8, 3: 4, 4: 2},
			k:       10,
			want:    5 * 4, // the geometric mean of 8, 4, 2
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := cost.Fit(tc.medians).Cap(tc.k)

			// assert
			if math.Abs(got-tc.want) > 1e-9*tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestFit_shouldRejectAZeroMedian(t *testing.T) {
	// setup
	defer func() {
		// assert: log 0 is not a cost, so the fit refuses it
		if recover() == nil {
			t.Error("want a panic, got none")
		}
	}()

	// execute
	cost.Fit(map[int]float64{2: 4, 3: 0, 4: 8})
}

func TestCaps_Reached(t *testing.T) {
	// setup: B_10 is 5 * 2 = 10 on both metrics (dollars and seconds).
	flat := cost.Extrapolation{Intercept: math.Log(2)}
	caps := cost.Caps{Tok: flat, Time: flat}
	testCases := map[string]struct {
		c    cost.Cost
		want bool
	}{
		"below both caps":   {c: cost.Cost{Tok: 9.9, Time: 9 * time.Second}, want: false},
		"token cap reached": {c: cost.Cost{Tok: 10, Time: 9 * time.Second}, want: true},
		"time cap reached":  {c: cost.Cost{Tok: 9.9, Time: 10 * time.Second}, want: true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := caps.Reached(10, tc.c)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestPilotStopped(t *testing.T) {
	testCases := map[string]struct {
		run       time.Duration
		sendBacks int
		want      bool
	}{
		"within both limits":        {run: 7*time.Hour + 59*time.Minute, sendBacks: 99, want: false},
		"run time reaches 8 hours":  {run: 8 * time.Hour, sendBacks: 0, want: true},
		"100 send-backs at a stage": {run: time.Hour, sendBacks: 100, want: true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := cost.PilotStopped(tc.run, tc.sendBacks)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestFitTime_shouldFitInSeconds(t *testing.T) {
	// setup
	medians := map[int]time.Duration{2: 2 * time.Second, 3: 3 * time.Second, 4: 4 * time.Second}

	// execute
	got := cost.FitTime(medians).Cap(10)

	// assert
	if want := 5.0 * 10; math.Abs(got-want) > 1e-9*want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestHumanTime_shouldAddHMinutesPerSendBackToTheTimeOnly(t *testing.T) {
	// setup: c^h = c^time + h f(k) (formal-plan.md 2.6, DR-070)
	per := map[int]cost.Cost{1: {Tok: 1, Time: time.Minute}, 2: {Tok: 2, Time: 2 * time.Minute}}

	// execute
	got := cost.HumanTime(per, map[int]int{2: 3, 9: 4}, 5*time.Minute)

	// assert
	want := map[int]cost.Cost{1: {Tok: 1, Time: time.Minute}, 2: {Tok: 2, Time: 17 * time.Minute}}
	if len(got) != 2 || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("want %v, got %v", want, got)
	}
	if per[2].Time != 2*time.Minute {
		t.Error("the input must not change")
	}
}
