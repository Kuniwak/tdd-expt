package cost_test

import (
	"testing"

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
