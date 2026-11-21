package cost_test

import (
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
