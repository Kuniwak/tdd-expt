// Package cost computes per-turn and per-stage costs and the truncation caps
// (formal-plan.md 1.10, 1.11).
package cost

import "time"

// Tokens counts the tokens of a turn, including subagents, by kind.
type Tokens struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Prices is the price per million tokens of each kind, fixed at the start of
// the experiment.
type Prices struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

const perMillion = 1_000_000

// Cost returns the token cost c^tok of the tokens.
func (t Tokens) Cost(p Prices) float64 {
	return (float64(t.Input)*p.Input +
		float64(t.Output)*p.Output +
		float64(t.CacheRead)*p.CacheRead +
		float64(t.CacheWrite)*p.CacheWrite) / perMillion
}

// TurnTime holds the durations measured for a turn.
type TurnTime struct {
	Wall           time.Duration
	UsageLimitWait time.Duration
	Hooks          time.Duration
}

// Cost returns the time cost c^time: wall-clock time minus the usage-limit
// wait and the harness hooks.
func (t TurnTime) Cost() time.Duration {
	return t.Wall - t.UsageLimitWait - t.Hooks
}
