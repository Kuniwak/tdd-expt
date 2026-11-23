// Package cost computes per-turn and per-stage costs and the truncation caps
// (formal-plan.md 1.10, 1.11).
package cost

import (
	"math"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/stats"
)

// Tokens counts the tokens of a turn, including subagents, by kind.
type Tokens struct {
	Input        int64
	Output       int64
	CacheRead    int64
	CacheWrite5m int64
	CacheWrite1h int64
}

// Prices is the price per million tokens of each kind, fixed at the start of
// the experiment.
type Prices struct {
	Input        float64
	Output       float64
	CacheRead    float64
	CacheWrite5m float64
	CacheWrite1h float64
}

// Opus55 is the list price of claude-opus-5-5 at the start of the experiment
// (2026-11-22, USD per million tokens). It reproduces the cost Claude Code
// reports for a turn.
var Opus55 = Prices{Input: 4, Output: 20, CacheRead: 0.2, CacheWrite5m: 5, CacheWrite1h: 8}

const perMillion = 1_000_000

// Cost returns the token cost c^tok of the tokens.
func (t Tokens) Cost(p Prices) float64 {
	return (float64(t.Input)*p.Input +
		float64(t.Output)*p.Output +
		float64(t.CacheRead)*p.CacheRead +
		float64(t.CacheWrite5m)*p.CacheWrite5m +
		float64(t.CacheWrite1h)*p.CacheWrite1h) / perMillion
}

// TurnTime holds the durations measured for a turn.
type TurnTime struct {
	Wall           time.Duration
	UsageLimitWait time.Duration
	Hooks          time.Duration
	// EndedWithError is true for a turn that Claude Code ended with an
	// error and the harness sends again: its time is lost to the
	// environment, like a usage-limit wait (DR-093, DR-114).
	EndedWithError bool
	// Retry is the time Claude Code spent retrying API calls in the turn
	// (session.Turn.RetryWait), lost to the environment like the time of a
	// turn that ended with an error (DR-117, decision 2).
	Retry time.Duration
}

// Cost returns the time cost c^time: wall-clock time minus the usage-limit
// wait, the harness hooks and Claude Code's API retries, or zero for a turn
// that ended with an error (formal-plan.md 1.10).
func (t TurnTime) Cost() time.Duration {
	if t.EndedWithError {
		return 0
	}
	return t.measured() - t.Retry
}

// Lost returns the time a turn that ended with an error left out of the
// time cost, or zero for any other turn.
func (t TurnTime) Lost() time.Duration {
	if !t.EndedWithError {
		return 0
	}
	return t.measured()
}

func (t TurnTime) measured() time.Duration {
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

// Stages of the pilot whose medians determine the caps (formal-plan.md 1.11).
// pilotStages are the stages whose pooled pilot medians are fitted:
// formal-plan.md 1.11 names 2..5, but the pilot scores stage 5 as a
// temporary milestone (DR-058), whose heavier scoring would steepen the fit;
// it is left out (assumptions-goal2.md G22).
var pilotStages = [...]int{2, 3, 4}

// Multipliers of the extrapolated per-stage cost (formal-plan.md 1.11).
const (
	ordinaryMultiplier  = 5
	milestoneMultiplier = 10
)

// Extrapolation is the fit log c~_j = Intercept + Slope log j of one metric.
type Extrapolation struct {
	Intercept float64
	Slope     float64
}

// Fit regresses the logs of the pilot medians c~_j (j = 2..4, G22) on log j by
// least squares, replacing a negative slope by zero (formal-plan.md 1.11).
func Fit(medians map[int]float64) Extrapolation {
	if len(medians) != len(pilotStages) {
		panic("cost: Fit needs the medians of exactly stages 2..4")
	}
	var xs, ys []float64
	for _, j := range pilotStages {
		c, ok := medians[j]
		if !ok || c <= 0 {
			panic("cost: Fit needs a positive median for each of stages 2..4")
		}
		xs = append(xs, math.Log(float64(j)))
		ys = append(ys, math.Log(c))
	}
	intercept, slope := stats.LeastSquares(xs, ys)
	if slope < 0 {
		// Least squares under the constraint slope = 0: the mean of the logs.
		return Extrapolation{Intercept: stats.Mean(ys)}
	}
	return Extrapolation{Intercept: intercept, Slope: slope}
}

// Extrapolate returns c^_k.
func (e Extrapolation) Extrapolate(k int) float64 {
	return math.Exp(e.Intercept + e.Slope*math.Log(float64(k)))
}

// Cap returns B_k: five times c^_k, or ten times at a milestone.
func (e Extrapolation) Cap(k int) float64 {
	return e.CapIn(stage.Full, k)
}

// CapIn returns B_k at stage k of the plan: c^ is extrapolated to the
// stage's position in the plan, the k of the analysis after a cut (G75),
// and the multiplier is that of a milestone if stage k is one.
func (e Extrapolation) CapIn(p stage.Plan, k int) float64 {
	c := e.Extrapolate(p.Position(k))
	if stage.IsMilestone(k) {
		return milestoneMultiplier * c
	}
	return ordinaryMultiplier * c
}

// Caps holds the extrapolations of both metrics. Time must be fitted with FitTime.
// Scale multiplies both multipliers (DR-092); zero means 1.
type Caps struct {
	Tok   Extrapolation
	Time  Extrapolation
	Scale float64
	// Stage1 is the pooled median of stage 1 in the pilot. Stage 1 is left
	// out of the fit because it may include the environment's setup
	// (formal-plan.md 1.11); its cap is five times this median (G34).
	Stage1 Cost
	// Plan is the plan of stages the caps apply to; the zero value is
	// stage.Full. It is not part of caps.json.
	Plan stage.Plan `json:"-"`
}

func (c Caps) scale() float64 {
	if c.Scale == 0 {
		return 1
	}
	return c.Scale
}

// Reached reports whether the per-stage cost at stage k has reached B^m_k on
// at least one metric, which truncates the trial (formal-plan.md 1.11).
func (c Caps) Reached(k int, spent Cost) bool {
	return spent.Tok >= c.TokCap(k) || spent.Time >= c.TimeCap(k)
}

// TokCap returns B^tok_k in dollars, scaled.
func (c Caps) TokCap(k int) float64 {
	return stageFactor(k) * c.ordinaryTokCap(k)
}

// TimeCap returns B^time_k, scaled.
func (c Caps) TimeCap(k int) time.Duration {
	return time.Duration(stageFactor(k) * float64(c.ordinaryTimeCap(k)))
}

// WaitBudget returns the budget of the turns that ended with an error and
// the pauses before resending them over a whole trial of the main
// experiment: the sum of B^time_k over the stages of the plan (DR-115,
// decision 2; DR-116, decision 1).
func (c Caps) WaitBudget() time.Duration {
	var sum time.Duration
	for _, k := range c.Plan.Stages() {
		sum += c.TimeCap(k)
	}
	return sum
}

// ModeCapFactor is how many times the cap of the ordinary rule B^m_k is at
// the stage of the modes (the owner's decision of 2026-11-23, DR-105): a
// safety net while stage 42 sends several counterexamples at once, to be
// reviewed with the stage-42 measurement.
const ModeCapFactor = 3

// stageFactor returns how many times the cap of the ordinary rule B^m_k is
// at stage k: ModeCapFactor at stage.Mode, 1 elsewhere.
func stageFactor(k int) float64 {
	if k == stage.Mode {
		return ModeCapFactor
	}
	return 1
}

// ordinaryTokCap returns the cap of the ordinary rule in dollars, scaled.
func (c Caps) ordinaryTokCap(k int) float64 {
	if k == 1 {
		return c.scale() * ordinaryMultiplier * c.Stage1.Tok
	}
	return c.scale() * c.Tok.CapIn(c.Plan, k)
}

// ordinaryTimeCap returns the cap of the ordinary rule, scaled.
func (c Caps) ordinaryTimeCap(k int) time.Duration {
	if k == 1 {
		return time.Duration(c.scale() * ordinaryMultiplier * float64(c.Stage1.Time))
	}
	return time.Duration(c.scale() * c.Time.CapIn(c.Plan, k) * float64(time.Second))
}

// reachedOrdinary reports whether the per-stage cost at stage k has reached
// the cap of the ordinary rule, which the calibration predicts truncations
// with (formal-plan.md 1.11, step 4).
func (c Caps) reachedOrdinary(k int, spent Cost) bool {
	return spent.Tok >= c.ordinaryTokCap(k) || spent.Time >= c.ordinaryTimeCap(k)
}

// TruncationRate returns the share of trials, given by their per-stage costs,
// that the caps of the ordinary rule would truncate at some stage.
func TruncationRate(c Caps, trials []map[int]Cost) float64 {
	if len(trials) == 0 {
		return 0
	}
	n := 0
	for _, t := range trials {
		for k, spent := range t {
			if c.reachedOrdinary(k, spent) {
				n++
				break
			}
		}
	}
	return float64(n) / float64(len(trials))
}

// Calibration limits of DR-092: the scale doubles while more than a fifth of
// the calibration trials would be truncated, up to 8 (40 times c^_k at an
// ordinary stage, 80 times at a milestone; assumptions-goal2.md G13).
const (
	maxTruncationRate = 0.2
	maxScale          = 8
)

// Calibrate returns the caps with the smallest scale (1, 2, 4, 8) at which at
// most a fifth of the calibration trials would be truncated, or scale 8.
func Calibrate(c Caps, trials []map[int]Cost) Caps {
	c.Scale = 1
	for c.Scale < maxScale && TruncationRate(c, trials) > maxTruncationRate {
		c.Scale *= 2
	}
	return c
}

// Limits that stop a pilot trial, which has no cost caps (formal-plan.md 1.11, DR-079).
const (
	PilotRunLimit      = 8 * time.Hour
	PilotSendBackLimit = 100
)

// PilotStopped reports whether a pilot trial is truncated: its run time has
// reached 8 hours, or the current stage has been sent back 100 times.
func PilotStopped(run time.Duration, sendBacksAtStage int) bool {
	return run >= PilotRunLimit || sendBacksAtStage >= PilotSendBackLimit
}

// FitTime fits the time medians in seconds, the unit Caps.Reached compares
// time caps in.
func FitTime(medians map[int]time.Duration) Extrapolation {
	seconds := make(map[int]float64, len(medians))
	for j, d := range medians {
		seconds[j] = d.Seconds()
	}
	return Fit(seconds)
}

// Add returns the sum of two token counts.
func (t Tokens) Add(u Tokens) Tokens {
	return Tokens{Input: t.Input + u.Input, Output: t.Output + u.Output, CacheRead: t.CacheRead + u.CacheRead,
		CacheWrite5m: t.CacheWrite5m + u.CacheWrite5m, CacheWrite1h: t.CacheWrite1h + u.CacheWrite1h}
}

// HumanTime returns the per-stage costs with the time including the
// person's time, c^h_r(k) = c^time_r(k) + h f_r(k), where f_r(k) is the
// send-backs at stage k (formal-plan.md 2.6, DR-070, DR-073). The token
// cost is kept; send-backs of stages without a cost are ignored.
func HumanTime(perStage map[int]Cost, sendBacks map[int]int, h time.Duration) map[int]Cost {
	out := make(map[int]Cost, len(perStage))
	for k, c := range perStage {
		out[k] = Cost{Tok: c.Tok, Time: c.Time + time.Duration(sendBacks[k])*h}
	}
	return out
}
