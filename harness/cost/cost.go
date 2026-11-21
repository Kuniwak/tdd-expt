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

// Cost is a cost on both metrics m in {tok, time}.
type Cost struct {
	Tok  float64
	Time time.Duration
}

// Add returns the sum of two costs.
func (c Cost) Add(d Cost) Cost {
	return Cost{Tok: c.Tok + d.Tok, Time: c.Time + d.Time}
}

// Turn is the cost of a turn and the stage k_t it ran in.
type Turn struct {
	Stage int
	Cost  Cost
}

// PerStage returns the per-stage cost c_r(k) of each stage reached
// (formal-plan.md 1.10).
func PerStage(turns []Turn) map[int]Cost {
	sums := map[int]Cost{}
	for _, t := range turns {
		sums[t.Stage] = sums[t.Stage].Add(t.Cost)
	}
	return sums
}
