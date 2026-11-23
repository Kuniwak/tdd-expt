package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// startFromGate returns the main experiment's first day: the day after the
// pilot's decision to proceed, which cmd/delta recorded in the pilot's
// runs directory (DR-110, the addendum after the second audit, 1).
func startFromGate(pilot string) (string, error) {
	b, err := os.ReadFile(filepath.Join(pilot, compliance.GateFile))
	if err != nil {
		return "", fmt.Errorf("no decision of the pilot: run cmd/delta first (%w)", err)
	}
	var r compliance.GateRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return "", fmt.Errorf("%s: %w", compliance.GateFile, err)
	}
	if r.Decision != compliance.Proceed {
		return "", fmt.Errorf("%s: the pilot decided %q: no main experiment", compliance.GateFile, r.Decision)
	}
	d, err := time.Parse("2006-01-02", r.Date)
	if err != nil {
		return "", fmt.Errorf("%s: %w", compliance.GateFile, err)
	}
	return d.AddDate(0, 0, 1).Format("2006-01-02"), nil
}

// fixedValues are the values of the flags that the fixed command of plan
// 3.4 leaves at their defaults (DR-110, the addendum after the second
// audit, 1); -start is fixed separately. -resets and the paths are facts of
// the run, not choices.
var fixedValues = map[string]string{
	"deadline":         "2026-12-21",
	"f-days":           "3",
	"five-hour-window": strconv.FormatBool(defaultFiveHourWindow),
	"window-scale":     strconv.Itoa(defaultWindowScale),
}

// deviations lists the flags set to values other than the fixed ones, for
// a warning: such a run must be recorded with its reason in docs/freeze.md.
// set maps the flags given to their values; start is the fixed start.
func deviations(set map[string]string, start string) []string {
	fixed := map[string]string{"start": start}
	for k, v := range fixedValues {
		fixed[k] = v
	}
	out := []string{}
	for k, v := range set {
		want, ok := fixed[k]
		if !ok || sameValue(v, want) {
			continue
		}
		out = append(out, fmt.Sprintf("-%s %s (fixed: %s)", k, v, want))
	}
	sort.Strings(out)
	return out
}

// sameValue compares two flag values as numbers or booleans when both are,
// and as text otherwise.
func sameValue(a, b string) bool {
	if x, err := strconv.ParseFloat(a, 64); err == nil {
		if y, err := strconv.ParseFloat(b, 64); err == nil {
			return x == y
		}
	}
	if x, err := strconv.ParseBool(a); err == nil {
		if y, err := strconv.ParseBool(b); err == nil {
			return x == y
		}
	}
	return a == b
}
