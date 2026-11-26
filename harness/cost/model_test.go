package cost_test

import (
	"math"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// million is a million tokens of each kind.
var million = cost.Tokens{Input: 1e6, Output: 1e6, CacheRead: 1e6, CacheWrite5m: 1e6, CacheWrite1h: 1e6}

func TestModelPrices_shouldPriceTheSubjectModelsAtTheirListPrices(t *testing.T) {
	// setup: the list prices of 2026-11-26 (platform.claude.com pricing page),
	// a million tokens of each kind in one call of a short prompt
	cases := []struct {
		model string
		want  float64
	}{
		{"claude-opus-5-5", 4 + 20 + 0.2 + 5 + 8},
		{"claude-sonnet-5-5", 2 + 10 + 0.1 + 2.5 + 4},
	}
	for _, c := range cases {
		// execute
		m, err := cost.ModelPrices(c.model)

		// assert
		if err != nil {
			t.Fatalf("%s: %v", c.model, err)
		}
		if got := m.CallCost(million); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: want %v, got %v", c.model, c.want, got)
		}
	}
}

func TestModelPrices_shouldPriceAHaikuCallByTheLengthOfItsPrompt(t *testing.T) {
	// setup: the prompt is every input token of the call, cache reads and
	// writes included; over 100,000 tokens the higher card applies
	m, err := cost.ModelPrices("claude-haiku-5-5")
	if err != nil {
		t.Fatal(err)
	}
	short := cost.Tokens{Input: 10_000, CacheRead: 80_000, CacheWrite5m: 10_000, Output: 1_000}
	long := cost.Tokens{Input: 10_000, CacheRead: 80_000, CacheWrite5m: 10_001, Output: 1_000}

	// execute
	gotShort, gotLong := m.CallCost(short), m.CallCost(long)

	// assert
	wantShort := (10_000*0.10 + 80_000*0.01 + 10_000*0.125 + 1_000*0.50) / 1e6
	wantLong := (10_000*0.50 + 80_000*0.05 + 10_001*0.625 + 1_000*2.50) / 1e6
	if math.Abs(gotShort-wantShort) > 1e-12 || math.Abs(gotLong-wantLong) > 1e-12 {
		t.Errorf("want %v and %v, got %v and %v", wantShort, wantLong, gotShort, gotLong)
	}
}

func TestModelPrices_shouldPriceOpusAsTheFixedPricesOfTheMainExperiment(t *testing.T) {
	// setup
	m, err := cost.ModelPrices("claude-opus-5-5")
	if err != nil {
		t.Fatal(err)
	}
	tokens := cost.Tokens{Input: 4, Output: 90, CacheRead: 37602, CacheWrite1h: 14241}

	// execute, assert: the same as cost.Opus55 for any call
	if got, want := m.CallCost(tokens), tokens.Cost(cost.Opus55); got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestModelPrices_shouldRefuseAModelWithoutAPriceTable(t *testing.T) {
	// execute
	_, err := cost.ModelPrices("claude-fable-5-2")

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestModel_Tiered_shouldTellWhetherACallsPriceDependsOnItsPrompt(t *testing.T) {
	// setup
	opus, _ := cost.ModelPrices("claude-opus-5-5")
	haiku, _ := cost.ModelPrices("claude-haiku-5-5")

	// execute, assert: a turn's sum can be priced only when not tiered
	if opus.Tiered() || !haiku.Tiered() {
		t.Errorf("want only Haiku tiered, got %v and %v", opus.Tiered(), haiku.Tiered())
	}
}
