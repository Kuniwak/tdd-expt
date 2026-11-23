// Package pilotb computes the main quantity and the decision of pilot b
// (docs/pilot-b-plan.md 5 and 8, DR-104, assumption G57): per trial, the sum
// of the per-stage token costs of stages 12 to 20 (13 to 20 with the merged
// stages of 8.4, merge.go); per pair of styles (R
// against X, R against A), whether the ratio of the medians is 1.2 or more
// and the ranges of the five trials do not overlap.
package pilotb

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Stages 12..20 make the main quantity; stage 11 takes over an existing
// project in a new session and is left out (DR-104 decision 2).
const (
	FirstCounted = 12
	LastStage    = 20
	takeover     = 11
)

// Trial is one trial of pilot b.
type Trial struct {
	// Tok and Time sum stages 12..20 (time in minutes); a truncated stage
	// enters at its lower bound and the stages after it are not observed.
	Tok, Time float64
	// Tok11 and Time11 add stage 11 (reported next to the main quantity).
	Tok11, Time11 float64
	// Truncated is set when the trial stopped at TruncatedStage (11..20).
	// A trial truncated at stage 11 observed none of stages 12..20: it
	// ranks highest, tied with the others truncated there, and enters the
	// medians as +Inf (DR-108, addendum 1).
	Truncated      bool
	TruncatedStage int
	// Missing is set for a trial recorded in missing.txt.
	Missing bool
	// Merged is set for a trial that merged pairs of stages (8.4,
	// MergedScorer); its stages are named by the first of each pair.
	Merged bool
	// firstCounted is the first stage of the main quantity: FirstCounted,
	// or FirstCountedMerged for a merged trial; 0 is FirstCounted.
	firstCounted int
}

// counted returns the first stage of the main quantity of the trial.
func (t Trial) counted() int {
	if t.firstCounted == 0 {
		return FirstCounted
	}
	return t.firstCounted
}

// FromSummary reads a trial from its summary.
func FromSummary(s trial.Summary) Trial {
	return FromSummaryFrom(s, FirstCounted)
}

// FromSummaryFrom reads a trial whose main quantity sums the stages from
// first to LastStage: FirstCounted, or FirstCountedMerged for merged stages.
func FromSummaryFrom(s trial.Summary, first int) Trial {
	t := Trial{firstCounted: first, Merged: first == FirstCountedMerged}
	if s.Outcome == trial.TruncatedAt {
		t.Truncated, t.TruncatedStage = true, s.Stage
	}
	for k, c := range s.PerStage {
		if k < takeover || k > LastStage {
			continue
		}
		min := c.Time.Minutes()
		t.Tok11 += c.Tok
		t.Time11 += min
		if k >= first {
			t.Tok += c.Tok
			t.Time += min
		}
	}
	return t
}

// Metric picks the sum a comparison uses.
type Metric func(Trial) float64

// Tokens and Minutes are the token and time sums of stages 12..20.
var (
	Tokens  Metric = func(t Trial) float64 { return t.Tok }
	Minutes Metric = func(t Trial) float64 { return t.Time }
)

// unobserved reports whether the trial was truncated before the first stage
// of its main quantity.
func unobserved(t Trial) bool { return t.Truncated && t.TruncatedStage < t.counted() }

// Costlier reports whether a ranks strictly above b (8.2): a truncated
// trial ranks above every trial that was not; of two truncated trials the
// earlier truncation ranks higher, and at the same stage the larger sum.
// Trials truncated at stage 11 are tied (DR-108, addendum 1).
func Costlier(a, b Trial, m Metric) bool {
	switch {
	case unobserved(a):
		return !unobserved(b)
	case unobserved(b):
		return false
	case a.Truncated && !b.Truncated:
		return true
	case !a.Truncated && b.Truncated:
		return false
	case a.Truncated && a.TruncatedStage != b.TruncatedStage:
		return a.TruncatedStage < b.TruncatedStage
	}
	return m(a) > m(b)
}

// Comparison is the outcome of comparing two styles (8.1, step 3).
type Comparison struct {
	// Medians of the sums (a trial truncated at 12..20 at its lower bound,
	// one truncated at stage 11 as +Inf) and the larger over the smaller
	// (NaN when a median is not positive or both are infinite; +Inf, "at or
	// above the cap", when only the larger is infinite).
	Medians [2]float64
	Ratio   float64
	// Apart is set when every trial of one style ranks above every trial of
	// the other (equal ranks overlap).
	Apart bool
	// Differs is Ratio >= 1.2 and Apart.
	Differs bool
	// N counts the trials used and Missing those left out.
	N, Missing [2]int
}

// Compare compares two styles on a metric.
func Compare(a, b []Trial, m Metric) Comparison {
	var c Comparison
	sides := [2][]Trial{}
	for i, ts := range [2][]Trial{a, b} {
		for _, t := range ts {
			if t.Missing {
				c.Missing[i]++
				continue
			}
			sides[i] = append(sides[i], t)
		}
		c.N[i] = len(sides[i])
		c.Medians[i] = median(sides[i], m)
	}
	lo, hi := min(c.Medians[0], c.Medians[1]), max(c.Medians[0], c.Medians[1])
	c.Ratio = hi / lo
	if !(lo > 0) {
		c.Ratio = nan()
	}
	c.Apart = c.N[0] > 0 && c.N[1] > 0 && (above(sides[0], sides[1], m) || above(sides[1], sides[0], m))
	c.Differs = c.Apart && c.Ratio >= 1.2
	return c
}

// above reports whether every trial of a ranks strictly above every trial of b.
func above(a, b []Trial, m Metric) bool {
	for _, x := range a {
		for _, y := range b {
			if !Costlier(x, y, m) {
				return false
			}
		}
	}
	return true
}

func median(ts []Trial, m Metric) float64 {
	if len(ts) == 0 {
		return nan()
	}
	v := make([]float64, len(ts))
	for i, t := range ts {
		v[i] = m(t)
		if unobserved(t) {
			v[i] = math.Inf(1)
		}
	}
	sort.Float64s(v)
	if len(v)%2 == 1 {
		return v[len(v)/2]
	}
	return (v[len(v)/2-1] + v[len(v)/2]) / 2
}

func nan() float64 { var z float64; return z / z }

// Decision is the rule of 8.1 on the token sums: R against X and R against
// A; the subject shows the styles apart in cost when either pair differs.
type Decision struct {
	RX, RA  Comparison
	Differs bool
}

// Decide applies 8.1 to the trials by style name ("R", "X", "A").
func Decide(by map[string][]Trial) Decision {
	d := Decision{RX: Compare(by["R"], by["X"], Tokens), RA: Compare(by["R"], by["A"], Tokens)}
	d.Differs = d.RX.Differs || d.RA.Differs
	return d
}

// ReadRuns reads the trials of a pilot b runs directory by style name: the
// accepted trials of done.txt ("<rep> <name> attempt<M>", from
// rep<N>/<name>/attempt<M>/summary.json) and the missing ones of
// missing.txt ("<rep> <name>").
func ReadRuns(dir string) (map[string][]Trial, error) {
	by := map[string][]Trial{}
	err := eachLine(filepath.Join(dir, "done.txt"), func(f []string) error {
		if len(f) != 3 {
			return fmt.Errorf("pilotb: malformed done.txt line %q", strings.Join(f, " "))
		}
		b, err := os.ReadFile(filepath.Join(dir, "rep"+f[0], f[1], f[2], "summary.json"))
		if err != nil {
			return err
		}
		var s struct {
			Summary trial.Summary `json:"summary"`
		}
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		first, err := firstCountedOf(filepath.Join(dir, "rep"+f[0], f[1], f[2], "start.json"))
		if err != nil {
			return err
		}
		by[f[1]] = append(by[f[1]], FromSummaryFrom(s.Summary, first))
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = eachLine(filepath.Join(dir, "missing.txt"), func(f []string) error {
		if len(f) != 2 {
			return fmt.Errorf("pilotb: malformed missing.txt line %q", strings.Join(f, " "))
		}
		by[f[1]] = append(by[f[1]], Trial{Missing: true})
		return nil
	})
	return by, err
}

// firstCountedOf reads whether the trial merged stages from its start.json
// (written by runtrial); a trial without one did not.
func firstCountedOf(path string) (int, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return FirstCounted, nil
	}
	if err != nil {
		return 0, err
	}
	var st struct {
		Merged bool `json:"merged"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return 0, err
	}
	if st.Merged {
		return FirstCountedMerged, nil
	}
	return FirstCounted, nil
}

// eachLine calls fn with the fields of each non-empty line; a missing file
// has no lines.
func eachLine(path string, fn func([]string) error) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fs := strings.Fields(sc.Text()); len(fs) > 0 {
			if err := fn(fs); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}
