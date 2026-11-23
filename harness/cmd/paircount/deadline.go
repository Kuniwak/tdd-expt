package main

import (
	"math"
	"strconv"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

// The deadline test of the pilot b (DR-110, the addendum after the second
// audit, 2) estimated whether the remaking of a stronger subject, the pilot
// a and a main experiment of at least 10 pairs fit before the deadline.
// DR-115 (decision 3) withdrew the stronger subject: whatever the pilot b
// shows, the pilot a goes on with the current subject (pilot-b-plan.md
// 8.4), and the test is left for reference only. There is no pilot a yet,
// so the estimate runs on the calibration alone: its costs uncapped and the
// testability measurement at the fixed agent's limits, both of which err
// toward fewer pairs.

// remakeDays is the days from the decision of the pilot b to the start of
// the main experiment with a stronger subject, had it been tried: remaking the subject, the
// pilot b on it, the checks of the freeze procedure, and the pilot a up to
// its decision (assumption G83).
const remakeDays = 7

// mainStartAfterRemaking returns the main experiment's first day after the
// remaking and the pilot a, from the day of the decision of the pilot b.
func mainStartAfterRemaking(decided string) (string, error) {
	d, err := time.Parse("2006-01-02", decided)
	if err != nil {
		return "", err
	}
	return d.AddDate(0, 0, remakeDays).Format("2006-01-02"), nil
}

// noCaps are caps no calibration trial reaches: the costs of its stages
// count in full. The ordinary caps are 10^12 dollars and 10^7 seconds
// (about 116 days) before the multipliers, which keep the time caps within
// a time.Duration.
func noCaps() cost.Caps {
	return cost.Caps{
		Tok:    cost.Extrapolation{Intercept: math.Log(1e12)},
		Time:   cost.Extrapolation{Intercept: math.Log(1e7)},
		Stage1: cost.Cost{Tok: 1e12, Time: 1e7 * time.Second},
	}
}

// testabilityBound is the cost and the hours of one testability
// measurement at the fixed agent's limits (G68).
func testabilityBound() (float64, float64) {
	usd, _ := strconv.ParseFloat(testability.BudgetUSD, 64)
	return usd, testability.MaxWall.Hours()
}

// fitsTenPairs reports whether plan 3.4's rule reaches 10 pairs with some
// cut, using the reset of the seven-day window as it does.
func fitsTenPairs(cuts []map[string]any) bool {
	for _, c := range cuts {
		if c["pairs_with_reset"].(int) >= 10 {
			return true
		}
	}
	return false
}

// deadlineVerdict is the deadline_test line of the output of -deadline-test:
// whether the remaking, the pilot a and 10 pairs would fit, for reference
// only, since the subject stays as it is either way (DR-115, decision 3).
func deadlineVerdict(fits bool) string {
	would := "would not fit"
	if fits {
		would = "would fit"
	}
	return "the remaking, the pilot a and at least 10 pairs " + would + " before the deadline; for reference only: go on to the pilot a with the current subject and, if the pilot b saw no difference, report it as a limitation (pilot-b-plan.md 8.4, DR-115 decision 3)"
}
