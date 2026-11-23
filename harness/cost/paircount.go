package cost

import (
	"math"
	"sort"
)

// CappedTrialCost returns the token cost a trial with the given per-stage
// costs would have spent under the caps: it stops at the first stage whose
// token or time cost reaches its cap, having spent the cap's token cost there
// at most (assumption G29).
func CappedTrialCost(c Caps, perStage map[int]Cost) float64 {
	var stages []int
	for k := range perStage {
		stages = append(stages, k)
	}
	sort.Ints(stages)
	total := 0.0
	for _, k := range stages {
		spent := perStage[k]
		if c.Reached(k, spent) {
			return total + math.Min(spent.Tok, c.TokCap(k))
		}
		total += spent.Tok
	}
	return total
}

// PairCountInput holds what the main experiment's number of pairs is
// computed from (assumptions G26, G29).
type PairCountInput struct {
	// Days is D: the days from the main experiment's start to the deadline,
	// less 3 days for the analysis and F days for the testability measurement.
	Days float64
	// PairHours is W: the wall-clock hours of the calibration pair's longer
	// trial, usage-limit waits included.
	PairHours float64
	// PairUtilization is u: the share of the seven-day window one main pair
	// uses, testability measurement included.
	PairUtilization float64
	// ExtraWindows is the number of resets of the seven-day window the study
	// may use: each adds one window to the D / 7 weeks (DR-108: one reset).
	ExtraWindows float64
}

// PairCountResult is the number of pairs and its two bounds.
type PairCountResult struct {
	WallClock, Window, Pairs int
}

// PairCount returns |P| = min(floor(D * 24 / W), floor((D / 7 + E) / u)),
// E being ExtraWindows.
func PairCount(in PairCountInput) PairCountResult {
	const eps = 1e-9 // 3 / 0.3 is 9.999... in floating point
	wall := int(math.Floor(in.Days*24/in.PairHours + eps))
	window := int(math.Floor((in.Days/7+in.ExtraWindows)/in.PairUtilization + eps))
	return PairCountResult{WallClock: wall, Window: window, Pairs: min(wall, window)}
}

// A StageCut is one of the cuts of formal-plan.md 3.4: whole schools are
// removed from the end, the mode stage 42 stays last, and the deletion stage
// 43 goes with JSDuck.
type StageCut int

const (
	CutNone StageCut = iota
	CutTypeScript
	CutTypeScriptAndJSDuck
)

func (c StageCut) String() string {
	return [...]string{"none", "typescript", "typescript+jsduck"}[c]
}

// Cut keeps the stages a cut leaves. The costs of the kept stages are those
// measured with every stage, which approximates the cut sequence (G35).
func Cut(perStage map[int]Cost, c StageCut) map[int]Cost {
	out := map[int]Cost{}
	for k, v := range perStage {
		switch {
		case c >= CutTypeScript && k >= 33 && k <= 41:
			continue
		case c >= CutTypeScriptAndJSDuck && (k >= 29 && k <= 32 || k == 43):
			continue
		}
		out[k] = v
	}
	return out
}
