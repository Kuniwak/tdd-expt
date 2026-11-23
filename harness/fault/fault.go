// Package fault classifies how a trial ended (formal-plan.md 3.6).
package fault

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return HarnessSide, "malformed summary: " + err.Error()
	}
	if s.Error != "" {
		return HarnessSide, s.Error
	}
	if s.Summary.Outcome == trial.TruncatedAt {
		// A turn that kept ending with an error is sent again until a cap
		// truncates the trial; the pair is not redone (DR-114).
		if s.Summary.TruncatedAtError {
			return AgentSide, "truncated while resending a turn that ended with an error"
		}
		last := lastTurn(dir)
		if last.TokenCapped {
			return AgentSide, "truncated at a turn stopped at the token cap"
		}
		if last.Stopped && !last.RetryCapped {
			return AgentSide, "truncated at a turn stopped at the time limit"
		}
		return AgentSide, "truncated"
	}
	return None, "completed"
}

// stops is how the harness stopped a turn in its middle.
type stops struct {
	TokenCapped bool
	Stopped     bool
	RetryCapped bool
}

// lastTurn returns how the last turn of turns.jsonl was stopped in its
// middle: at the token cap or at the time limit (formal-plan.md 1.11),
// which names the path without the group or a value (G123, G125). It is the
// zero value without a readable last turn.
func lastTurn(dir string) stops {
	b, err := os.ReadFile(filepath.Join(dir, "turns.jsonl"))
	if err != nil {
		return stops{}
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var e struct{ Turn stops }
	if json.Unmarshal([]byte(lines[len(lines)-1]), &e) != nil {
		return stops{}
	}
	return e.Turn
}

// MaxRedos is how many times a pair is redone after harness-side faults;
// a pair failing a fourth time is recorded as missing (formal-plan.md 3.6).
const MaxRedos = 3
