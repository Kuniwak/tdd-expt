// Package compliance computes the test-first rate of a trial from its record
// (formal-plan.md 1.12).
package compliance

import "slices"

// Kind is the kind of an observed event.
type Kind int

const (
	// BodyChange is a change of the body code (code other than test cases).
	BodyChange Kind = iota
	// TestChange is a change of test files; Tests is the set of test cases
	// after it.
	TestChange
	// Run is a run of the test runner; Green is true when every test passed.
	Run
)

// Event is one observed event, in the order of the record.
type Event struct {
	Kind  Kind
	Tests []string
	Green bool
}

// Episode is a span of the record between green runs (formal-plan.md 1.12).
type Episode struct {
	Behavioral  bool
	Refactoring bool
	TestFirst   bool
	// Red is true when a run in the episode failed (recorded, not used for TestFirst).
	Red bool
}

// Episodes splits the record into episodes. Between green runs, an episode
// changes behavior when it changes the body and the set of test cases (at a
// green boundary every result is a pass, so results change only with the
// set), and is a refactoring when it changes the body only. A record without
// any green run is split at each body change, and an episode changes
// behavior when it adds or changes test cases.
func Episodes(events []Event) []Episode {
	hasGreen := slices.ContainsFunc(events, func(e Event) bool { return e.Kind == Run && e.Green })
	var out []Episode
	var tests []string // test cases at the start of the current episode
	var cur struct {
		body, testChanged, testFirst, red bool
		testsAtStart                      []string
		lastTests                         []string
	}
	start := func(t []string) {
		cur.body, cur.testChanged, cur.testFirst, cur.red = false, false, false, false
		cur.testsAtStart, cur.lastTests = t, t
	}
	finish := func() {
		var behavioral bool
		if hasGreen {
			behavioral = cur.body && !sameSet(cur.testsAtStart, cur.lastTests)
		} else {
			behavioral = cur.body && cur.testChanged
		}
		out = append(out, Episode{
			Behavioral:  behavioral,
			Refactoring: cur.body && !behavioral,
			TestFirst:   behavioral && cur.testFirst,
			Red:         cur.red,
		})
		tests = cur.lastTests
	}
	start(nil)
	for _, e := range events {
		switch e.Kind {
		case TestChange:
			if !cur.body {
				cur.testFirst = true
			}
			cur.testChanged = true
			cur.lastTests = e.Tests
		case BodyChange:
			if !hasGreen && cur.body {
				// Without green runs, every body change closes an episode.
				finish()
				start(tests)
				cur.body = true
				continue
			}
			cur.body = true
		case Run:
			if !e.Green {
				cur.red = true
				continue
			}
			if hasGreen {
				finish()
				start(cur.lastTests)
			}
		}
	}
	finish()
	return out
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// TestFirstRate returns rho_r: the share of behavioral episodes that are
// test-first, or 0 without behavioral episodes (formal-plan.md 1.12).
func TestFirstRate(episodes []Episode) float64 {
	behavioral, first := 0, 0
	for _, e := range episodes {
		if e.Behavioral {
			behavioral++
			if e.TestFirst {
				first++
			}
		}
	}
	if behavioral == 0 {
		return 0
	}
	return float64(first) / float64(behavioral)
}

// DidTDD reports whether a trial counts as having done TDD: rho_r >= 0.5.
func DidTDD(rate float64) bool { return rate >= 0.5 }
