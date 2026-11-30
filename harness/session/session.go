// Package session runs one turn of Claude Code non-interactively
// (formal-plan.md 1.9): it sends a message, watches tool calls to interrupt
// one that runs longer than the limit, notices the usage limit, and collects
// the token usage of the turn.
package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// Spec configures how turns are run. Every field is required but Hooks.
type Spec struct {
	// Pricing converts the turn's running token usage, call by call, into
	// its cost for the limit of RunLimited.
	Pricing cost.Model
	// Command and Args start Claude Code; the turn's flags are appended.
	Command string
	Args    []string
	Dir     string
	Env     []string
	Model   string
	// ToolLimit is how long one tool call may run before the turn is
	// interrupted (formal-plan.md 1.9, 60 seconds).
	ToolLimit time.Duration
	// KillGrace is how long an interrupted turn may take to exit before its
	// process group is killed.
	KillGrace time.Duration
	// Signal delivers a signal to the turn's process, whose process group id
	// is pgid; LocalSignal signals the group, and a containerized turn must
	// also signal the process inside the container.
	Signal func(pgid int, sig syscall.Signal)
	// Transcript receives every event line of every turn.
	Transcript io.Writer
	Stderr     io.Writer
	// Hooks returns the time the harness's hooks have taken since the turn
	// began, which the time cost leaves out; the turn's time limit is
	// extended by it (formal-plan.md 1.10, 1.11; G125). Nil means none.
	Hooks func() time.Duration
	// MessageOnStdin sends the message on standard input instead of as the
	// last argument, for messages longer than one argument may be (128 KB
	// on Linux; the qualitative coder's prompts, G160). False for the trials.
	MessageOnStdin bool
}

// Turn is the outcome of one turn.
type Turn struct {
	SessionID string
	// Tokens is the token usage of the turn by model, subagents included,
	// read from model_usage_since_last_result. A turn cut before its result
	// is not counted in the next (checked on the real agent image); its
	// tokens come from the stream (TokensFromStream, assumption G28).
	Tokens map[string]cost.Tokens
	// Calls is the usage of each API call the stream reported, in the order
	// of the calls, subagents included: a model priced by the length of each
	// call's prompt (Haiku 5.5) is priced from it (G153).
	Calls []cost.Tokens
	// ReportedCost is the cost Claude Code reports for the same usage, and
	// SessionTotal its cumulative cost of the session (total_cost_usd); the
	// health check compares their sums.
	ReportedCost float64
	SessionTotal float64
	Wall         time.Duration
	// Interrupted is true when the harness interrupted a tool call that ran
	// past ToolLimit.
	Interrupted bool
	// LimitedUntil is the reset time when the usage limit stopped the turn:
	// from a rate_limit_event, or from an API error of the limit's own kind
	// (G126); an hour after its result event when the error has no reset time
	// (G127).
	LimitedUntil *time.Time
	// ResetUnknown is true when LimitedUntil is the hour's guess for an
	// error without its reset time (G127).
	ResetUnknown bool
	// Completed is true when Claude Code reported the turn as finished.
	Completed bool
	// ResultSubtype is the subtype of the turn's result event, such as
	// "success" or "error_max_budget_usd" (a stop at --max-budget-usd), or
	// empty without a result event.
	ResultSubtype string
	// Stopped is true when the harness stopped the turn at its time limit,
	// or at its retry budget (RunLimited).
	Stopped bool
	// RetryCapped is true when the harness stopped the turn at its retry
	// budget, not at its time limit (RunLimited; G117).
	RetryCapped bool
	// RetryWait is the time Claude Code spent retrying API calls that
	// failed with a retryable error: from each system event of subtype
	// api_retry to the next event of another kind, or to the turn's end
	// (assumption G115).
	RetryWait time.Duration
	// TokenCapped is true when RunLimited stopped the turn at its token limit.
	TokenCapped bool
	// TokensFromStream is true when the turn ended without a result event
	// and Tokens sums the usage of the API calls the stream reported.
	TokensFromStream bool
	// Error describes why Claude Code ended the turn with an error, as
	// "<terminal reason>: <API error>", or is empty.
	Error string
	// ToolCalls lists the tool calls of the turn in order.
	ToolCalls []ToolCall
}

// EndedWithError reports whether Claude Code ended the turn without
// completing it for a reason other than the harness's interruption, the
// harness's time or token limit, or the usage limit: an error result, or no
// result at all. Such a turn is sent again (DR-093, DR-114).
func (t Turn) EndedWithError() bool {
	return !t.Completed && !t.Interrupted && !t.Stopped && !t.TokenCapped && t.LimitedUntil == nil
}

// ToolCall is one tool call seen in the transcript.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// Run sends the message, resuming the session if sessionID is not empty, and
// waits until the turn ends or runs for maxWall, when it is stopped.
func (s Spec) Run(sessionID, message string, maxWall time.Duration) (Turn, error) {
	return s.RunLimited(sessionID, message, maxWall, math.Inf(1), 0)
}

// RunLimited is Run that also stops the turn once its token cost, summed over
// the API calls the stream reports so far, reaches maxTok dollars at Pricing
// (formal-plan.md 1.11: the cap applies in the middle of a turn). The usage
// of the result event, which arrives after the stop, stays the turn's usage.
// With a positive maxRetry, the time Claude Code spends retrying API calls
// (Turn.RetryWait) does not count toward maxWall, and the turn is stopped
// once that time reaches maxRetry instead (DR-116, decision 1; G115). With
// zero, it counts toward maxWall like any other time of the turn. The time of
// the hooks (Spec.Hooks) does not count toward maxWall either: when maxWall
// runs out, it is extended by the hooks' time not yet added (G125).
func (s Spec) RunLimited(sessionID, message string, maxWall time.Duration, maxTok float64, maxRetry time.Duration) (Turn, error) {
	if s.Env == nil || s.Transcript == nil || s.Stderr == nil || s.Signal == nil || s.ToolLimit <= 0 || s.KillGrace <= 0 || s.Model == "" {
		return Turn{}, errors.New("session: Spec.Env, Transcript, Stderr, Signal, ToolLimit, KillGrace, and Model are required")
	}
	args := append([]string{}, s.Args...)
	args = append(args, "-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--model", s.Model, "--dangerously-skip-permissions")
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	if !s.MessageOnStdin {
		args = append(args, "--", message)
	}
	cmd := exec.Command(s.Command, args...)
	cmd.Dir, cmd.Env, cmd.Stderr = s.Dir, s.Env, s.Stderr
	if s.MessageOnStdin {
		cmd.Stdin = strings.NewReader(message)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Turn{}, err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return Turn{}, err
	}
	pgid := cmd.Process.Pid
	k := &killer{signal: func(sig syscall.Signal) { s.Signal(pgid, sig) }, grace: s.KillGrace}
	w := watch{limit: s.ToolLimit, open: map[string]time.Time{}, interrupt: k.stop}
	stop := w.start()
	b := &budget{limit: maxTok, pricing: s.Pricing, seen: map[string]cost.Tokens{}, exceed: k.stop}
	clk := newClock(maxWall, maxRetry, s.Hooks, k.stop)
	turn, readErr := read(stdout, s.Transcript, &w, b, clk)
	if readErr != nil {
		// Claude Code may still be writing: stop it, and read the rest of
		// its output so that it does not block on a full pipe and the wait
		// below returns.
		s.Signal(pgid, syscall.SIGKILL)
	}
	_, _ = io.Copy(io.Discard, stdout)
	turn.TokenCapped = b.capped
	for _, id := range b.order {
		turn.Calls = append(turn.Calls, b.seen[id])
	}
	if turn.Tokens == nil && len(b.seen) > 0 {
		// Killed before the result event: the usage of the API calls the
		// stream reported is the best record of the turn's tokens.
		var sum cost.Tokens
		for _, u := range b.seen {
			sum = sum.Add(u)
		}
		turn.Tokens = map[string]cost.Tokens{s.Model: sum}
		turn.TokensFromStream = true
	}
	turn.Stopped, turn.RetryCapped, turn.RetryWait = clk.end()
	stop()
	waitErr := cmd.Wait()
	k.end()
	turn.Wall = time.Since(start)
	turn.Interrupted = w.fired()
	if readErr != nil {
		return turn, readErr
	}
	if turn.SessionID == "" {
		return turn, fmt.Errorf("session: no session id in the transcript (exit: %v)", waitErr)
	}
	return turn, nil
}

// event is the part of a stream-json line the harness reads.
type event struct {
	Type           string `json:"type"`
	Subtype        string `json:"subtype"`
	SessionID      string `json:"session_id"`
	IsError        bool   `json:"is_error"`
	TerminalReason string `json:"terminal_reason"`
	APIError       string `json:"api_error"`
	Message        struct {
		ID    string `json:"id"`
		Usage *struct {
			InputTokens   int64 `json:"input_tokens"`
			OutputTokens  int64 `json:"output_tokens"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			CacheCreation struct {
				Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
				Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
		Content []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
		} `json:"content"`
	} `json:"message"`
	// Event is the raw API stream event of a stream_event line
	// (--include-partial-messages).
	Event struct {
		Type    string `json:"type"`
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
		Usage struct {
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"event"`
	TotalCostUSD  float64       `json:"total_cost_usd"`
	RateLimitInfo rateLimitInfo `json:"rate_limit_info"`
	// APIErrorParams holds, for an API error of kind usage_limit_reached,
	// the usage limit that refused the request (G126).
	APIErrorParams struct {
		RateLimitInfo rateLimitInfo `json:"rate_limit_info"`
	} `json:"api_error_params"`
	// UsageSinceLastResult is this turn's usage; modelUsage, which is
	// cumulative over a resumed session, is not used.
	UsageSinceLastResult map[string]struct {
		InputTokens          int64   `json:"inputTokens"`
		OutputTokens         int64   `json:"outputTokens"`
		CacheReadInputTokens int64   `json:"cacheReadInputTokens"`
		CacheCreation5m      int64   `json:"cacheCreationEphemeral5mInputTokens"`
		CacheCreation1h      int64   `json:"cacheCreationEphemeral1hInputTokens"`
		CostUSD              float64 `json:"costUSD"`
	} `json:"model_usage_since_last_result"`
}

// rateLimitInfo is the usage limit's state: of a rate_limit_event, or of
// an API error that the limit refused.
type rateLimitInfo struct {
	Status   string `json:"status"`
	ResetsAt int64  `json:"resetsAt"`
}

// usageLimitReached is the kind (api_error) of an API error by which the
// account's usage limit refused a request: a plan limit (five-hour,
// seven-day, or per model) or a spend cap (Claude Code 2.1.330; G126).
const usageLimitReached = "usage_limit_reached"

// UnknownResetWait is how long a turn waits for a usage limit whose reset
// time Claude Code did not report (G127).
const UnknownResetWait = time.Hour

func read(r io.Reader, transcript io.Writer, w *watch, b *budget, clk *clock) (Turn, error) {
	var t Turn
	var current string // id of the message being streamed
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var e event
		malformed := json.Unmarshal(line, &e)
		if malformed != nil {
			// An event of a type the harness does not read may have fields
			// of other shapes, like the string message of a permission_denied
			// system event (Claude Code 2.1.330); only its type matters.
			var h struct {
				Type      string `json:"type"`
				SessionID string `json:"session_id"`
			}
			if json.Unmarshal(line, &h) == nil && !readTypes[h.Type] {
				e, malformed = event{Type: h.Type, SessionID: h.SessionID}, nil
			}
		}
		if keep(e) {
			if _, err := transcript.Write(append(append([]byte{}, line...), '\n')); err != nil {
				return t, err
			}
		}
		if malformed != nil {
			return t, fmt.Errorf("session: malformed event %q: %w", line, malformed)
		}
		if e.SessionID != "" {
			t.SessionID = e.SessionID
		}
		clk.observe(e.Type == "system" && e.Subtype == "api_retry")
		switch e.Type {
		case "assistant":
			// The usage limit may refuse a request without a
			// rate_limit_event: an API error of its own kind (G126).
			if e.APIError == usageLimitReached && e.APIErrorParams.RateLimitInfo.ResetsAt > 0 {
				reset := time.Unix(e.APIErrorParams.RateLimitInfo.ResetsAt, 0)
				t.LimitedUntil = &reset
			}
			for _, c := range e.Message.Content {
				if c.Type == "tool_use" {
					t.ToolCalls = append(t.ToolCalls, ToolCall{ID: c.ID, Name: c.Name, Input: c.Input})
					// A subagent call stays open while the subagent works; the
					// limit applies to the tool calls inside it, which the
					// transcript also carries.
					if !subagentTools[c.Name] {
						w.opened(c.ID)
					}
				}
			}
			if u := e.Message.Usage; u != nil && e.Message.ID != "" {
				b.add(e.Message.ID, cost.Tokens{Input: u.InputTokens, Output: u.OutputTokens, CacheRead: u.CacheRead,
					CacheWrite5m: u.CacheCreation.Ephemeral5m, CacheWrite1h: u.CacheCreation.Ephemeral1h})
			}
		case "stream_event":
			// The assistant events carry a message's usage at its start; the
			// final output tokens arrive in message_delta.
			switch e.Event.Type {
			case "message_start":
				current = e.Event.Message.ID
			case "message_delta":
				if current != "" {
					b.final(current, e.Event.Usage.OutputTokens)
				}
			}
		case "user":
			for _, b := range e.Message.Content {
				if b.Type == "tool_result" {
					w.closed(b.ToolUseID)
				}
			}
		case "rate_limit_event":
			if e.RateLimitInfo.Status != "allowed" && e.RateLimitInfo.Status != "allowed_warning" {
				reset := time.Unix(e.RateLimitInfo.ResetsAt, 0)
				t.LimitedUntil = &reset
			}
		case "result":
			// A turn cut by an API error still reports subtype "success",
			// with is_error set.
			t.Completed = e.Subtype == "success" && !e.IsError
			t.ResultSubtype = e.Subtype
			if e.IsError {
				t.Error = e.TerminalReason + ": " + e.APIError
			}
			if e.APIError == usageLimitReached && t.LimitedUntil == nil {
				reset := time.Now().Add(UnknownResetWait)
				t.LimitedUntil, t.ResetUnknown = &reset, true
			}
			t.Tokens = map[string]cost.Tokens{}
			t.ReportedCost, t.SessionTotal = 0, e.TotalCostUSD
			for model, u := range e.UsageSinceLastResult {
				t.Tokens[model] = cost.Tokens{Input: u.InputTokens, Output: u.OutputTokens, CacheRead: u.CacheReadInputTokens, CacheWrite5m: u.CacheCreation5m, CacheWrite1h: u.CacheCreation1h}
				t.ReportedCost += u.CostUSD
			}
		}
	}
	return t, sc.Err()
}

// budget stops the turn when its running token cost reaches the limit. The
// stream repeats a message's usage on every event of the message, so the
// usage is kept per message id.
type budget struct {
	limit   float64
	pricing cost.Model
	seen    map[string]cost.Tokens
	order   []string // the message ids in the order first seen
	capped  bool
	exceed  func()
}

// readTypes are the types of the events whose fields the harness reads; a
// line of these types that does not decode is a broken stream.
var readTypes = map[string]bool{"assistant": true, "user": true, "stream_event": true, "rate_limit_event": true, "result": true}

// keep reports whether a line goes to the transcript: every line except the
// content deltas of partial messages, which repeat the assistant events.
func keep(e event) bool {
	return e.Type != "stream_event" || e.Event.Type == "message_start" || e.Event.Type == "message_delta"
}

// final sets the output tokens of a message to its final count.
func (b *budget) final(id string, output int64) {
	t := b.seen[id]
	t.Output = output
	b.add(id, t)
}

func (b *budget) add(id string, t cost.Tokens) {
	// A message's output only grows; an assistant event after message_delta
	// still carries the count at the message's start.
	if prev, ok := b.seen[id]; ok && prev.Output > t.Output {
		t.Output = prev.Output
	}
	if _, ok := b.seen[id]; !ok {
		b.order = append(b.order, id)
	}
	b.seen[id] = t
	if b.capped {
		return
	}
	total := 0.0
	for _, u := range b.seen {
		total += b.pricing.CallCost(u)
	}
	if total >= b.limit {
		b.capped = true
		b.exceed()
	}
}

// killer stops Claude Code: SIGINT, then SIGKILL after the grace. Once the
// turn has ended it sends nothing: its signals reach every Claude Code in
// the agent's container (pkill), and a SIGKILL left pending by a turn that
// ended within the grace would kill the next turn's Claude Code before its
// first event.
type killer struct {
	mu     sync.Mutex
	signal func(syscall.Signal)
	grace  time.Duration
	timers []*time.Timer
	ended  bool
}

func (k *killer) stop() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.ended {
		return
	}
	k.signal(syscall.SIGINT)
	k.timers = append(k.timers, time.AfterFunc(k.grace, func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		if !k.ended {
			k.signal(syscall.SIGKILL)
		}
	}))
}

// end cancels the pending SIGKILLs once the turn has ended.
func (k *killer) end() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.ended = true
	for _, t := range k.timers {
		t.Stop()
	}
}

// clock stops a turn at its time limit. With a retry budget, the time in
// Claude Code's retries of failed API calls, from an api_retry event to the
// next event of another kind, is bounded by the budget instead of the time
// limit (G115). The time limit is extended by the time of the harness's
// hooks, read when it runs out (G125).
type clock struct {
	mu        sync.Mutex
	separate  bool // the retries have their own budget
	wallLeft  time.Duration
	retryLeft time.Duration
	retrying  bool
	since     time.Time // start of the current period, retrying or not
	retried   time.Duration
	timer     *time.Timer
	gen       int // the timer's generation; a stale timer does nothing
	stopped   bool
	atRetry   bool // stopped at the retry budget
	done      bool
	hooks     func() time.Duration // nil without hooks
	credited  time.Duration        // the hooks' time added to the time limit
	fire      func()
}

func newClock(maxWall, maxRetry time.Duration, hooks func() time.Duration, fire func()) *clock {
	c := &clock{separate: maxRetry > 0, wallLeft: maxWall, retryLeft: maxRetry, since: time.Now(), hooks: hooks, fire: fire}
	c.arm(maxWall)
	return c
}

// arm starts a new timer for the current period; c.mu is held or c is new.
func (c *clock) arm(d time.Duration) {
	c.gen++
	gen := c.gen
	c.timer = time.AfterFunc(max(d, 0), func() { c.expire(gen) })
}

// expire stops the turn when the timer of generation gen runs out, unless
// the time limit, which ran out, is extended by the hooks' time not yet
// added. The hooks are read without c.mu held.
func (c *clock) expire(gen int) {
	c.mu.Lock()
	if c.done || gen != c.gen {
		c.mu.Unlock()
		return
	}
	if c.hooks != nil && !(c.retrying && c.separate) {
		c.mu.Unlock()
		ran := time.Now()
		h := c.hooks()
		c.mu.Lock()
		if c.done || gen != c.gen {
			c.mu.Unlock()
			return
		}
		if extra := h - c.credited; extra > 0 {
			c.credited = h
			c.wallLeft += extra
			// The time the hooks took to read counts toward the limit.
			c.arm(extra - time.Since(ran))
			c.mu.Unlock()
			return
		}
	}
	c.stopped, c.atRetry = true, c.retrying && c.separate
	c.mu.Unlock()
	c.fire()
}

// observe notes an event, which is a retry (api_retry) or not.
func (c *clock) observe(retry bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if retry == c.retrying || c.done {
		return
	}
	now := time.Now()
	elapsed := now.Sub(c.since)
	if c.retrying {
		c.retried += elapsed
	}
	if c.separate && !c.stopped {
		if c.retrying {
			c.retryLeft -= elapsed
		} else {
			c.wallLeft -= elapsed
		}
		c.timer.Stop()
		if retry {
			c.arm(c.retryLeft)
		} else {
			c.arm(c.wallLeft)
		}
	}
	c.retrying, c.since = retry, now
}

// end stops the clock at the turn's end and returns whether it stopped the
// turn, whether it did so at the retry budget, and the time of the retries.
func (c *clock) end() (stopped, atRetry bool, retried time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done = true
	c.timer.Stop()
	if c.retrying {
		c.retried += time.Since(c.since)
		c.retrying = false
	}
	return c.stopped, c.atRetry, c.retried
}

// subagentTools are the tools that start a subagent.
var subagentTools = map[string]bool{"Agent": true, "Task": true}

// watch interrupts the turn when a tool call stays open past the limit.
type watch struct {
	mu        sync.Mutex
	limit     time.Duration
	open      map[string]time.Time
	interrupt func()
	didFire   bool
}

func (w *watch) opened(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.open[id] = time.Now()
}

func (w *watch) closed(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open, id)
}

func (w *watch) fired() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.didFire
}

func (w *watch) start() (stop func()) {
	done := make(chan struct{})
	tick := time.NewTicker(min(w.limit/10, time.Second))
	go func() {
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-tick.C:
				w.mu.Lock()
				for _, since := range w.open {
					if !w.didFire && now.Sub(since) >= w.limit {
						w.didFire = true
						w.interrupt()
					}
				}
				w.mu.Unlock()
			}
		}
	}()
	return func() { close(done) }
}

// LocalSignal signals the process group.
func LocalSignal(pgid int, sig syscall.Signal) {
	_ = syscall.Kill(-pgid, sig)
}
