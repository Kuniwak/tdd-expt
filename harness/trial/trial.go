// Package trial runs one trial: it sends the requests of the stages, scores
// every turn, and answers by the end-of-turn rule (formal-plan.md 1.9) until
// the trial completes or is truncated (1.11).
package trial

import (
	"errors"
	"fmt"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// RunTurn runs one turn: it sends the message, resuming the session if
// sessionID is not empty, and stops the turn after maxWall.
// It also stops the turn once the turn's token cost reaches maxTok dollars.
// maxRetry is as in session.Spec.RunLimited.
type RunTurn func(sessionID, message string, maxWall time.Duration, maxTok float64, maxRetry time.Duration) (session.Turn, error)

// ScoreTurn scores the implementation at the end of a turn at stage k; n
// counts the scorings at that stage so far (formal-plan.md 1.5, seeds).
type ScoreTurn func(k int, scope protocol.Scope, n int) (protocol.Result, error)

// HookTime returns the time the harness's hooks took during the last turn.
type HookTime func() time.Duration

// Sleep waits until the time.
type Sleep func(until time.Time)

// Pause waits for the duration before a turn that ended with an error is
// sent again, and returns the time it waited.
type Pause func(d time.Duration) time.Duration

// Check returns an error when a component of the harness the turns depend
// on (the containers) has stopped, which is a harness-side fault.
type Check func() error

// TokLeft returns the token cost in dollars the next turn at stage k may
// spend before the stage reaches its cap (formal-plan.md 1.11), or +Inf
// without a cap.
type TokLeft func(k int, spent cost.Cost) float64

// TimeLeft returns how long the next turn at stage k may run before the trial
// is truncated, so that cost is also watched during a turn (formal-plan.md 1.11).
// spent and run are as in Truncated.
type TimeLeft func(k int, spent cost.Cost, run time.Duration) time.Duration

// Truncated decides whether the trial is truncated at stage k, given the
// per-stage cost so far, the trial's run time, and the send-backs at k
// (formal-plan.md 1.11: cost caps for the main experiment, run time and
// send-backs for the pilot). run includes the time of the turns that ended
// with an error, of the pauses before resending them, and of Claude Code's
// retries in the other turns, which the time cost leaves out (DR-117,
// decision 2), so that a trial resending them stops at the run time on
// the wall clock (DR-114, addendum; DR-115). Without a wait budget, the
// time of spent also includes the time of the stage's turns that ended
// with an error; in the main experiment, Config.WaitBudget bounds them, the
// pauses and Claude Code's retries in the other turns instead, and spent
// has none of them (DR-115; DR-116, decision 1; G115). It is checked after
// every turn, and again after a send-back, a pause before a resend, and a
// wait for the usage limit, which may end where it truncates the trial
// (G129).
type Truncated func(k int, spent cost.Cost, run time.Duration, sendBacks int) bool

// Config holds the dependencies of a trial. Every field but Plan is required.
type Config struct {
	// Plan is the plan of stages the trial runs; the zero value is
	// stage.Full.
	Plan      stage.Plan
	Type      stage.RequestType
	Pricing   cost.Model
	Turn      RunTurn
	Score     ScoreTurn
	HookTime  HookTime
	Sleep     Sleep
	Pause     Pause
	Check     Check
	Truncated Truncated
	TimeLeft  TimeLeft
	TokLeft   TokLeft
	// WaitBudget, when positive, bounds the time of the turns that ended
	// with an error and the pauses before resending them over the whole
	// trial: each pause is cut to what is left of it, and the trial is
	// truncated at its stage once they use it up (the main experiment: the
	// sum of the stages' time caps; DR-115, DR-116 decision 1). It also
	// bounds Claude Code's retries of failed API calls within the other
	// turns, through the retry budget of each turn (G115). None of these
	// then counts toward the stage's time cap. When zero, they are bounded
	// by the run time, as in the pilot and the calibration.
	WaitBudget time.Duration
	// FirstStage and FirstMessage start the trial: stage 1 with its request,
	// or, in the pilot b, a later stage of an existing project with the
	// request for it (docs/pilot-b-plan.md).
	FirstStage   int
	FirstMessage string
	// LastStage ends the trial when the stage is passed: 3 in the shakedown,
	// 5 in the pilot, stage.Count in the main experiment (formal-plan.md 3.1).
	LastStage int
	// Scope picks the scored scope of a stage: protocol.ScopeOf, or with
	// stage 5 as a temporary milestone in the pilot (formal-plan.md 3.1).
	Scope func(k int) protocol.Scope
	// Log receives one entry per turn.
	Log func(Entry) error
	// Ended, when set, tells that the trials have ended: the main
	// experiment's trials on 2026-12-18 0:00. No turn is sent then, and the
	// trial is truncated at the stage it is at (DR-120, G139).
	Ended func() bool
	// Next, when set, gives the step after a scored turn at stage k in place
	// of the plan's next stage (protocol.NextIn): the merged stages of the
	// pilot b (docs/pilot-b-plan.md 8.4) go two stages on.
	Next func(k int, r protocol.Result) protocol.Step
}

// Outcome is how a trial ended.
type Outcome int

const (
	Completed Outcome = iota
	TruncatedAt
)

// Entry records one turn.
type Entry struct {
	Stage     int
	Message   string
	Turn      session.Turn
	Cost      cost.Cost
	Result    *protocol.Result // nil when the turn was not scored
	UsageWait time.Duration
	// ResendWait is the pause after a turn that ended with an error, before
	// it was sent again: the time Pause waited, which is less than asked
	// when the wait ended early.
	ResendWait  time.Duration
	Interrupted bool
}

// Summary is the outcome of a trial.
type Summary struct {
	Outcome Outcome
	// Stage is the last stage reached: 43 when completed, the truncated
	// stage otherwise.
	Stage     int
	PerStage  map[int]cost.Cost
	SendBacks map[int]int
	// Interventions counts interrupted tool calls; UsageLimits counts the
	// times the usage limit stopped a turn.
	Interventions int
	UsageLimits   int
	// Resends counts the turns sent again after ending with an error;
	// ErrorTime is the time of the turns that ended with an error and
	// ResendWait the pauses before sending them again, both excluded from
	// the time cost. Both count toward the run time, and in the main
	// experiment toward the wait budget instead of the stages' time caps;
	// without a budget, ErrorTime also counts toward the stage's limits
	// (DR-093, DR-114, DR-115, DR-116).
	Resends    int
	ErrorTime  time.Duration
	ResendWait time.Duration
	// RetryTime is the time of Claude Code's retries of failed API calls
	// (session.Turn.RetryWait) in the turns that did not end with an
	// error, whose time is lost anyway. It is excluded from the time cost
	// (DR-117, decision 2) and counts toward the run time, and in the main
	// experiment toward the wait budget instead of the stage's time cap
	// (G115).
	RetryTime time.Duration
	// TruncatedAtError is true when the trial was truncated at a turn that
	// ended with an error, while it was being sent again (DR-114), or when
	// the wait budget ran out in Claude Code's retries (G117).
	TruncatedAtError bool
}

// LongestPause is the longest pause before a turn that ended with an error
// is sent again (assumption G88).
const LongestPause = 30 * time.Minute

// ResendPause is the pause before sending again a turn that ended with an
// error, the n-th in a row (n >= 1): a minute, doubled each time up to
// LongestPause (assumption G88).
func ResendPause(n int) time.Duration {
	d := time.Minute
	for i := 1; i < n && d < LongestPause; i++ {
		d *= 2
	}
	return min(d, LongestPause)
}

// Run runs the trial.
func (c Config) Run() (Summary, error) {
	if c.FirstStage < stage.FirstJSDoc || c.FirstStage > c.LastStage {
		return Summary{}, fmt.Errorf("trial: first stage %d outside stages 1 to %d", c.FirstStage, c.LastStage)
	}
	sum := Summary{PerStage: map[int]cost.Cost{}, SendBacks: map[int]int{}}
	k, msg, sid := c.FirstStage, c.FirstMessage, ""
	scorings := map[int]int{}
	var run time.Duration
	// lost is the time of the turns that ended with an error at each stage.
	lost := map[int]time.Duration{}
	// used returns what the limits are checked against at stage k: the
	// per-stage cost, and the trial's run time with the time of the turns
	// that ended with an error and of the pauses before resending them,
	// which the time cost leaves out (DR-114, addendum; G92, DR-115).
	// Without a wait budget, the per-stage cost also has the time of the
	// stage's turns that ended with an error; with one, that time counts
	// toward the budget instead (DR-116, decision 1). The time of Claude
	// Code's retries in the other turns is out of the per-stage cost (DR-117,
	// decision 2) and in the run time, and with a budget counts toward it
	// (G115). The usage-limit waits are in neither.
	used := func() (cost.Cost, time.Duration) {
		spent := sum.PerStage[k]
		if c.WaitBudget <= 0 {
			spent.Time += lost[k]
		}
		return spent, run + sum.ErrorTime + sum.ResendWait + sum.RetryTime
	}
	// waited is what the wait budget has been spent on.
	waited := func() time.Duration { return sum.ErrorTime + sum.ResendWait + sum.RetryTime }
	budgetUsed := func() bool { return c.WaitBudget > 0 && waited() >= c.WaitBudget }
	failures := 0
	for {
		if c.Ended != nil && c.Ended() {
			sum.Outcome, sum.Stage = TruncatedAt, k
			return sum, nil
		}
		spent, ran := used()
		turn, err := c.Turn(sid, msg, c.TimeLeft(k, spent, ran), c.TokLeft(k, spent), c.retryLeft(waited()))
		if err != nil {
			return sum, err
		}
		sid = turn.SessionID
		e := Entry{Stage: k, Message: msg, Turn: turn}
		incomplete := turn.EndedWithError()
		// Claude Code ended the turn with an error: send the same message
		// again, whatever the error, as a user would. The turn's time is
		// lost to the environment and excluded from the time cost; its
		// tokens are counted (DR-093). The time of Claude Code's retries in
		// any other turn is lost too (DR-117, decision 2).
		tt := cost.TurnTime{Wall: turn.Wall, Hooks: c.HookTime(), EndedWithError: incomplete, Retry: turn.RetryWait}
		e.Cost = cost.Cost{Tok: c.tokenCost(turn), Time: tt.Cost()}
		sum.ErrorTime += tt.Lost()
		lost[k] += tt.Lost()
		if !incomplete {
			sum.RetryTime += turn.RetryWait
		}
		sum.PerStage[k] = sum.PerStage[k].Add(e.Cost)
		run += e.Cost.Time
		// A turn stopped at the token cap truncates the trial even if the
		// final usage came in below the running estimate, and a turn
		// stopped at the time limit even if the time cost came in below it
		// (formal-plan.md 1.11): the session extends the limit by the hooks
		// that ended before the stop, but not by one still running then
		// (G125). A turn whose
		// retries used up the wait budget truncates it too (G117). A turn
		// stopped at the time limit is named as such even if the wait
		// budget is used up as well (G125).
		atTimeLimit := turn.Stopped && !turn.RetryCapped
		if spent, ran := used(); turn.TokenCapped || atTimeLimit || c.Truncated(k, spent, ran, sum.SendBacks[k]) || !incomplete && budgetUsed() {
			sum.Outcome, sum.Stage, sum.TruncatedAtError = TruncatedAt, k, incomplete || budgetUsed() && !atTimeLimit
			return sum, c.Log(e)
		}
		if !incomplete {
			// The pauses start over after any turn that did not end with
			// an error, the usage limit included.
			failures = 0
		}
		if turn.LimitedUntil != nil {
			sum.UsageLimits++
			start := time.Now()
			c.Sleep(*turn.LimitedUntil)
			e.UsageWait = time.Since(start)
			// The limits are checked again after the wait, which may end
			// where they truncate the trial: in the main experiment, at the
			// end of its waits (G129).
			if spent, ran := used(); c.Truncated(k, spent, ran, sum.SendBacks[k]) {
				sum.Outcome, sum.Stage = TruncatedAt, k
				return sum, c.Log(e)
			}
			if !turn.Completed {
				msg = protocol.Resume
				if err := c.Log(e); err != nil {
					return sum, err
				}
				continue
			}
		}
		if incomplete {
			// Sent again without a limit on the number, until the turn
			// recovers or a cap truncates the trial (DR-114), unless a
			// component of the harness has stopped (formal-plan.md 3.6).
			if err := c.Check(); err != nil {
				return sum, errors.Join(c.Log(e), fmt.Errorf("trial: turn at stage %d ended with an error (%s), and the harness is broken: %w", k, turn.Error, err))
			}
			failures++
			// The pause ends where the wait budget, or without one the run
			// time, would truncate the trial; the trial then stops without
			// sending the turn again (DR-115).
			spent, ran := used()
			e.ResendWait = c.Pause(min(ResendPause(failures), c.pauseLeft(k, spent, ran, waited())))
			sum.ResendWait += e.ResendWait
			if err := c.Log(e); err != nil {
				return sum, err
			}
			if spent, ran := used(); budgetUsed() || c.Truncated(k, spent, ran, sum.SendBacks[k]) {
				sum.Outcome, sum.Stage, sum.TruncatedAtError = TruncatedAt, k, true
				return sum, nil
			}
			sum.Resends++
			continue
		}
		if turn.Interrupted {
			sum.Interventions++
			e.Interrupted = true
			msg = protocol.Interrupt
			if err := c.Log(e); err != nil {
				return sum, err
			}
			continue
		}
		result, err := c.Score(k, c.Scope(k), scorings[k])
		scorings[k]++
		if err != nil {
			return sum, err
		}
		e.Result = &result
		if err := c.Log(e); err != nil {
			return sum, err
		}
		if result.Counterexample != nil {
			sum.SendBacks[k]++
			// The pilot stops when the send-backs at a stage reach the
			// limit, before sending the next one (formal-plan.md 1.11).
			if spent, ran := used(); c.Truncated(k, spent, ran, sum.SendBacks[k]) {
				sum.Outcome, sum.Stage = TruncatedAt, k
				return sum, nil
			}
		}
		step := c.next(k, result)
		if step.Done || result.Counterexample == nil && k == c.LastStage {
			sum.Outcome, sum.Stage = Completed, k
			return sum, nil
		}
		k, msg = step.Stage, step.Message
	}
}

// pauseLeft is the longest the next pause before resending may be: what is
// left of the wait budget after the errored turns, the pauses and the
// retries so far (waited), or without one the time left at the stage.
func (c Config) pauseLeft(k int, spent cost.Cost, run, waited time.Duration) time.Duration {
	if c.WaitBudget > 0 {
		return max(c.WaitBudget-waited, 0)
	}
	return c.TimeLeft(k, spent, run)
}

// retryLeft is the retry budget of the next turn: what is left of the wait
// budget, or zero without one, when the retries count toward the turn's
// time limit (G115).
func (c Config) retryLeft(waited time.Duration) time.Duration {
	if c.WaitBudget <= 0 {
		return 0
	}
	return c.WaitBudget - waited
}

// next returns the step after a scored turn at stage k.
func (c Config) next(k int, r protocol.Result) protocol.Step {
	if c.Next != nil {
		return c.Next(k, r)
	}
	return protocol.NextIn(c.Plan, c.Type, k, r)
}

// tokenCost prices every model's tokens at the subject model's prices
// (formal-plan.md 1.10, 2.7). A model priced by the length of each call's
// prompt is priced from the turn's calls (G153).
func (c Config) tokenCost(t session.Turn) float64 {
	total := 0.0
	if c.Pricing.Tiered() {
		for _, call := range t.Calls {
			total += c.Pricing.CallCost(call)
		}
		return total
	}
	for _, tok := range t.Tokens {
		total += tok.Cost(c.Pricing.Prices)
	}
	return total
}
