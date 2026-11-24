// Package fault classifies how a trial ended (formal-plan.md 3.6).
package fault

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Class is the class of a trial's end.
type Class int

const (
	// None: the trial completed.
	None Class = iota
	// AgentSide: the trial was truncated (formal-plan.md 1.11), also while
	// a turn that ended with an error was being sent again (DR-114).
	AgentSide
	// HarnessSide: a harness-side fault; both trials of the pair are redone.
	HarnessSide
)

// Classify classifies a trial record. A record without a summary was cut off
// (a crash of the harness or a power loss of the host), which is a
// harness-side fault.
func Classify(dir string) (Class, string) {
	b, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return HarnessSide, "no summary: the harness stopped before the trial ended"
	}
	if err != nil {
		return HarnessSide, err.Error()
	}
	var s struct {
		Summary trial.Summary `json:"summary"`
		Error   string        `json:"error"`
		// Deadline tells a truncation by the end of the main experiment's
		// trials on 2026-12-18 (DR-120, G129).
		Deadline bool `json:"deadline"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return HarnessSide, "malformed summary: " + err.Error()
	}
	if s.Error != "" {
		return HarnessSide, s.Error
	}
	if s.Summary.Outcome == trial.TruncatedAt {
		last := lastTurn(dir)
		// A turn whose API retries used up the wait budget is stopped there
		// and truncates the trial like a resend does (G117), but is named
		// apart from it (G134), also after the deadline (G140).
		if last.Turn.RetryCapped {
			return AgentSide, "truncated at a turn whose API retries used up the wait budget"
		}
		// The deadline names the truncation however the trial was at it:
		// waiting or at the end of a turn (DR-120, G140). A turn stopped at
		// the token cap or the time limit never has it.
		if s.Deadline {
			return AgentSide, "truncated by the deadline of the main experiment's trials (2026-12-18)"
		}
		// A turn that kept ending with an error is sent again until a cap
		// truncates the trial; the pair is not redone (DR-114).
		if s.Summary.TruncatedAtError {
			return AgentSide, "truncated while resending a turn that ended with an error"
		}
		if last.Turn.TokenCapped {
			return AgentSide, "truncated at a turn stopped at the token cap"
		}
		if last.Turn.Stopped && !last.Turn.RetryCapped {
			return AgentSide, "truncated at a turn stopped at the time limit"
		}
		if last.UsageWait > 0 {
			return AgentSide, "truncated after a wait for the usage limit"
		}
		return AgentSide, "truncated"
	}
	return None, "completed"
}

// ending is how the last turn of a trial ended.
type ending struct {
	// Turn tells how the harness stopped the turn in its middle.
	Turn struct {
		TokenCapped bool
		Stopped     bool
		RetryCapped bool
	}
	// UsageWait is the wait for the usage limit after the turn.
	UsageWait time.Duration
}

// lastTurn returns how the last turn of turns.jsonl ended: stopped in its
// middle at the token cap, at the time limit (formal-plan.md 1.11) or at
// the wait budget by its API retries, or followed by a wait for the usage
// limit, which name the path without the group or a value (G123, G125,
// G129, G134). It is the zero value without a readable last turn.
func lastTurn(dir string) ending {
	b, err := os.ReadFile(filepath.Join(dir, "turns.jsonl"))
	if err != nil {
		return ending{}
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var e ending
	if json.Unmarshal([]byte(lines[len(lines)-1]), &e) != nil {
		return ending{}
	}
	return e
}

// MaxRedos is how many times a pair is redone after harness-side faults;
// a pair failing a fourth time is recorded as missing (formal-plan.md 3.6).
const MaxRedos = 3
