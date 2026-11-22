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
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// Spec configures how turns are run. Every field is required.
type Spec struct {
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
}

// Turn is the outcome of one turn.
type Turn struct {
	SessionID string
	// Tokens is the token usage of the turn by model, subagents included,
	// read from model_usage_since_last_result: the usage since the previous
	// result event, so a turn cut before its result is counted in the next.
	Tokens map[string]cost.Tokens
	// ReportedCost is the cost Claude Code reports for the same usage, and
	// SessionTotal its cumulative cost of the session (total_cost_usd); the
	// health check compares their sums.
	ReportedCost float64
	SessionTotal float64
	Wall         time.Duration
	// Interrupted is true when the harness interrupted a tool call that ran
	// past ToolLimit.
	Interrupted bool
	// LimitedUntil is the reset time when the usage limit stopped the turn.
	LimitedUntil *time.Time
	// Completed is true when Claude Code reported the turn as finished.
	Completed bool
	// Stopped is true when the harness stopped the turn at its time limit.
	Stopped bool
	// Error describes why Claude Code ended the turn with an error, as
	// "<terminal reason>: <API error>", or is empty.
	Error string
	// ToolCalls lists the tool calls of the turn in order.
	ToolCalls []ToolCall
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
	if s.Env == nil || s.Transcript == nil || s.Stderr == nil || s.Signal == nil || s.ToolLimit <= 0 || s.KillGrace <= 0 || s.Model == "" {
		return Turn{}, errors.New("session: Spec.Env, Transcript, Stderr, Signal, ToolLimit, KillGrace, and Model are required")
	}
	args := append([]string{}, s.Args...)
	args = append(args, "-p", "--output-format", "stream-json", "--verbose", "--model", s.Model, "--dangerously-skip-permissions")
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	args = append(args, "--", message)
	cmd := exec.Command(s.Command, args...)
	cmd.Dir, cmd.Env, cmd.Stderr = s.Dir, s.Env, s.Stderr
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
	w := watch{limit: s.ToolLimit, open: map[string]time.Time{}, interrupt: func() {
		s.Signal(pgid, syscall.SIGINT)
		time.AfterFunc(s.KillGrace, func() { s.Signal(pgid, syscall.SIGKILL) })
	}}
	stop := w.start()
	var stopped bool
	var stoppedMu sync.Mutex
	deadline := time.AfterFunc(maxWall, func() {
		stoppedMu.Lock()
		stopped = true
		stoppedMu.Unlock()
		s.Signal(pgid, syscall.SIGINT)
		time.AfterFunc(s.KillGrace, func() { s.Signal(pgid, syscall.SIGKILL) })
	})
	turn, readErr := read(stdout, s.Transcript, &w)
	deadline.Stop()
	stop()
	stoppedMu.Lock()
	turn.Stopped = stopped
	stoppedMu.Unlock()
	waitErr := cmd.Wait()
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
		Content []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
		} `json:"content"`
	} `json:"message"`
	TotalCostUSD  float64 `json:"total_cost_usd"`
	RateLimitInfo struct {
		Status   string `json:"status"`
		ResetsAt int64  `json:"resetsAt"`
	} `json:"rate_limit_info"`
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

func read(r io.Reader, transcript io.Writer, w *watch) (Turn, error) {
	var t Turn
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if _, err := transcript.Write(append(append([]byte{}, line...), '\n')); err != nil {
			return t, err
		}
		var e event
		if err := json.Unmarshal(line, &e); err != nil {
			return t, fmt.Errorf("session: malformed event %q: %w", line, err)
		}
		if e.SessionID != "" {
			t.SessionID = e.SessionID
		}
		switch e.Type {
		case "assistant":
			for _, b := range e.Message.Content {
				if b.Type == "tool_use" {
					t.ToolCalls = append(t.ToolCalls, ToolCall{ID: b.ID, Name: b.Name, Input: b.Input})
					// A subagent call stays open while the subagent works; the
					// limit applies to the tool calls inside it, which the
					// transcript also carries.
					if !subagentTools[b.Name] {
						w.opened(b.ID)
					}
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
			if e.IsError {
				t.Error = e.TerminalReason + ": " + e.APIError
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
