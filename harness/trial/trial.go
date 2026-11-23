// Package trial runs one trial: it sends the requests of the stages, scores
// every turn, and answers by the end-of-turn rule (formal-plan.md 1.9) until
// the trial completes or is truncated (1.11).
package trial

import (
	"fmt"
	"regexp"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// RunTurn runs one turn: it sends the message, resuming the session if
// sessionID is not empty, and stops the turn after maxWall.
// It also stops the turn once the turn's token cost reaches maxTok dollars.
type RunTurn func(sessionID, message string, maxWall time.Duration, maxTok float64) (session.Turn, error)

// ScoreTurn scores the implementation at the end of a turn at stage k; n
// counts the scorings at that stage so far (formal-plan.md 1.5, seeds).
type ScoreTurn func(k int, scope protocol.Scope, n int) (protocol.Result, error)

// HookTime returns the time the harness's hooks took during the last turn.
type HookTime func() time.Duration

// Sleep waits until the time.
type Sleep func(until time.Time)

// TokLeft returns the token cost in dollars the next turn at stage k may
// spend before the stage reaches its cap (formal-plan.md 1.11), or +Inf
// without a cap.
type TokLeft func(k int, spent cost.Cost) float64

// TimeLeft returns how long the next turn at stage k may run before the trial
// is truncated, so that cost is also watched during a turn (formal-plan.md 1.11).
type TimeLeft func(k int, spent cost.Cost, run time.Duration) time.Duration

// Truncated decides whether the trial is truncated at stage k, given the
// per-stage cost so far, the trial's run time, and the send-backs at k
// (formal-plan.md 1.11: cost caps for the main experiment, run time and
// send-backs for the pilot).
type Truncated func(k int, spent cost.Cost, run time.Duration, sendBacks int) bool

// Config holds the dependencies of a trial. Every field but Plan is required.
type Config struct {
	// Plan is the plan of stages the trial runs; the zero value is
	// stage.Full.
	Plan      stage.Plan
	Type      stage.RequestType
	Prices    cost.Prices
	Turn      RunTurn
	Score     ScoreTurn
	HookTime  HookTime
	Sleep     Sleep
	Truncated Truncated
	TimeLeft  TimeLeft
	TokLeft   TokLeft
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
}

// Outcome is how a trial ended.
type Outcome int

const (
	Completed Outcome = iota
	TruncatedAt
)

// Entry records one turn.
type Entry struct {
	Stage       int
	Message     string
	Turn        session.Turn
	Cost        cost.Cost
	Result      *protocol.Result // nil when the turn was not scored
	UsageWait   time.Duration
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
	// Resends counts the turns sent again after ending without completing;
	// ErrorTime is their time, excluded from the time cost (DR-093).
	Resends   int
	ErrorTime time.Duration
}

// MaxResends is how many times in a row a turn that ends without completing
// is sent again before the trial stops with a harness-side fault (DR-093).
const MaxResends = 3

// Run runs the trial.
func (c Config) Run() (Summary, error) {
	if c.FirstStage < stage.FirstJSDoc || c.FirstStage > c.LastStage {
		return Summary{}, fmt.Errorf("trial: first stage %d outside stages 1 to %d", c.FirstStage, c.LastStage)
	}
	sum := Summary{PerStage: map[int]cost.Cost{}, SendBacks: map[int]int{}}
	k, msg, sid := c.FirstStage, c.FirstMessage, ""
	scorings := map[int]int{}
	var run time.Duration
	failures := 0
	for {
		turn, err := c.Turn(sid, msg, c.TimeLeft(k, sum.PerStage[k], run), c.TokLeft(k, sum.PerStage[k]))
		if err != nil {
			return sum, err
		}
		sid = turn.SessionID
		e := Entry{Stage: k, Message: msg, Turn: turn}
		e.Cost = cost.Cost{Tok: c.tokenCost(turn), Time: cost.TurnTime{Wall: turn.Wall, Hooks: c.HookTime()}.Cost()}
		incomplete := !turn.Completed && !turn.Interrupted && !turn.Stopped && !turn.TokenCapped && turn.LimitedUntil == nil
		if incomplete {
			// Claude Code ended the turn with an error: send the same message
			// again, whatever the error, as a user would. The turn's time is
			// lost to the environment and excluded from the time cost; its
			// tokens are counted (DR-093).
			sum.ErrorTime += e.Cost.Time
			e.Cost.Time = 0
		}
		sum.PerStage[k] = sum.PerStage[k].Add(e.Cost)
		run += e.Cost.Time
		// A turn stopped at the token cap truncates the trial even if the
		// final usage came in below the running estimate.
		if turn.TokenCapped || c.Truncated(k, sum.PerStage[k], run, sum.SendBacks[k]) {
			sum.Outcome, sum.Stage = TruncatedAt, k
			return sum, c.Log(e)
		}
		if turn.LimitedUntil != nil {
			sum.UsageLimits++
			start := time.Now()
			c.Sleep(*turn.LimitedUntil)
			e.UsageWait = time.Since(start)
			if !turn.Completed {
				msg = protocol.Resume
				if err := c.Log(e); err != nil {
					return sum, err
				}
				continue
			}
		}
		if incomplete {
			if err := c.Log(e); err != nil {
				return sum, err
			}
			failures++
			if failures > MaxResends {
				// Not recovered by resending: a harness-side fault
				// (formal-plan.md 3.6).
				return sum, unrecovered(k, failures, turn.Error)
			}
			sum.Resends++
			continue
		}
		failures = 0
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
			if c.Truncated(k, sum.PerStage[k], run, sum.SendBacks[k]) {
				sum.Outcome, sum.Stage = TruncatedAt, k
				return sum, nil
			}
		}
		step := protocol.NextIn(c.Plan, c.Type, k, result)
		if step.Done || result.Counterexample == nil && k == c.LastStage {
			sum.Outcome, sum.Stage = Completed, k
			return sum, nil
		}
		k, msg = step.Stage, step.Message
	}
}

// tokenCost prices every model's tokens at the fixed prices (formal-plan.md
// 1.10: the Opus 5.5 price table).
func (c Config) tokenCost(t session.Turn) float64 {
	total := 0.0
	for _, tok := range t.Tokens {
		total += tok.Cost(c.Prices)
	}
	return total
}

// unrecoveredRE matches the harness fault of a turn that resending did not
// recover, as unrecovered writes it.
var unrecoveredRE = regexp.MustCompile(`(?s)trial: turn at stage \d+ ended without completing \d+ times in a row \((.*)\)$`)

// unrecovered is the harness fault of a turn that ended without completing
// MaxResends + 1 times in a row; reason is the last turn's error.
func unrecovered(k, failures int, reason string) error {
	return fmt.Errorf("trial: turn at stage %d ended without completing %d times in a row (%s)", k, failures, reason)
}

// UnrecoveredKind returns the kind of error of a turn that resending did not
// recover (DR-093), from a harness fault message such as the error of
// summary.json: the last turn's error as Claude Code gave it (its terminal
// reason and API error), or "unknown" when it gave none. ok is false for
// any other fault.
func UnrecoveredKind(msg string) (kind string, ok bool) {
	m := unrecoveredRE.FindStringSubmatch(msg)
	if m == nil {
		return "", false
	}
	if m[1] == "" {
		return "unknown", true
	}
	return m[1], true
}
