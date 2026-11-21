// Package fault classifies how a trial ended (formal-plan.md 3.6).
package fault

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Class is the class of a trial's end.
type Class int

const (
	// None: the trial completed.
	None Class = iota
	// AgentSide: the trial was truncated (formal-plan.md 1.11).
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
		return AgentSide, "truncated"
	}
	return None, "completed"
}

// MaxRedos is how many times a pair is redone after harness-side faults;
// a pair failing a fourth time is recorded as missing (formal-plan.md 3.6).
const MaxRedos = 3
