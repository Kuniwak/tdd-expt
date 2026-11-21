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
	prices := cost.Prices{Input: 5, Output: 25, CacheRead: 0.5, CacheWrite: 6.25}
	tokens := cost.Tokens{Input: 1_000_000, Output: 2_000_000, CacheRead: 4_000_000, CacheWrite: 8_000_000}

	// execute
	got := tokens.Cost(prices)

	// assert
	if want := 5.0 + 50 + 2 + 50; got != want {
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
			medians: map[int]float64{2: 4, 3: 6, 4: 8, 5: 10},
			k:       10,
			want:    5 * 20,
		},
		"milestone caps at ten times the extrapolation": {
			medians: map[int]float64{2: 4, 3: 6, 4: 8, 5: 10},
			k:       19,
			want:    10 * 38,
		},
		"negative slope is replaced by zero": {
			medians: map[int]float64{2: 8, 3: 4, 4: 2, 5: 1},
			k:       10,
			want:    5 * math.Sqrt(8),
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
	medians := map[int]time.Duration{2: 2 * time.Second, 3: 3 * time.Second, 4: 4 * time.Second, 5: 5 * time.Second}

	// execute
	got := cost.FitTime(medians).Cap(10)

	// assert
	if want := 5.0 * 10; math.Abs(got-want) > 1e-9*want {
		t.Errorf("want %v, got %v", want, got)
	}
}
