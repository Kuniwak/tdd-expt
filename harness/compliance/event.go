package compliance

import "slices"

// Class is the class of one harness event (formal-plan.md 1.12, DR-097).
type Class int

const (
	// TestFirst: a test change in the window, before the implementation point.
	TestFirst Class = iota
	// DeemedTestFirst: no test change in the window, but the implementation
	// point itself changes tests (both in one tool call).
	DeemedTestFirst
	// NotTestFirst: no test change in the window or at the implementation point.
	NotTestFirst
	// NoImplementation: agreement on S never increased before the stage ended.
	NoImplementation
)

func (c Class) String() string {
	return [...]string{"test-first", "deemed-test-first", "not-test-first", "no-implementation"}[c]
}

// Observed is one snapshot after an event, as the judgment needs it.
type Observed struct {
	// TestChange: the snapshot added, changed, or deleted a code file that
	// imports node:test or vitest (DR-098).
	TestChange bool
	// Callable is false when parse could not be called or timed out on the
	// snapshot; such snapshots are left out of the agreement comparison.
	Callable bool
	// Agreed is the set of inputs of S (with their mode) on which the
	// snapshot's parse agrees with the requirement.
	Agreed map[string]bool
}

// Classify judges one event from the agreement on S before the event
// (baseline: the last callable snapshot before it, or empty) and the
// snapshots after it up to the end of its stage, in order. The
// implementation point is the first callable snapshot that agrees on an
// input no snapshot had agreed on since the baseline: restoring an agreement
// that a refactoring broke is not a gain (assumptions-goal2.md G18). The
// window is everything after the event and before that point.
func Classify(baseline map[string]bool, after []Observed) Class {
	return ClassifyEvent(baseline, after).Class
}

// Judgment is the classification of one event.
type Judgment struct {
	Class Class
	// TestLast splits NotTestFirst (DR-106, metric 4): a snapshot after the
	// implementation point and up to the end of the stage changes tests.
	// It is false for every other class.
	TestLast bool
	// Window is the number of snapshots in the window W, after the event
	// and before the implementation point: the first Window snapshots of
	// After (formal-plan.md 2.6, red in the window). It is 0 without an
	// implementation point.
	Window int
}

// ClassifyEvent is Classify with the details of the judgment.
func ClassifyEvent(baseline map[string]bool, after []Observed) Judgment {
	p := point(baseline, after)
	if p < 0 {
		return Judgment{Class: NoImplementation}
	}
	tested := func(s Observed) bool { return s.TestChange }
	switch {
	case slices.ContainsFunc(after[:p], tested):
		return Judgment{Class: TestFirst, Window: p}
	case after[p].TestChange:
		return Judgment{Class: DeemedTestFirst, Window: p}
	}
	return Judgment{Class: NotTestFirst, TestLast: slices.ContainsFunc(after[p+1:], tested), Window: p}
}

// point returns the index of the implementation point in after, or -1.
func point(baseline map[string]bool, after []Observed) int {
	seen := map[string]bool{}
	for x := range baseline {
		seen[x] = true
	}
	for i, s := range after {
		if s.Callable && gained(seen, s.Agreed) {
			return i
		}
		for x := range s.Agreed {
			seen[x] = true
		}
	}
	return -1
}

func gained(prev, cur map[string]bool) bool {
	for x := range cur {
		if !prev[x] {
			return true
		}
	}
	return false
}

// Rates returns rho+ (deemed test-first counted as test-first) and rho-
// (not counted) over the events with an implementation point (assumption
// G16), or 0 when there is none (formal-plan.md 1.12).
func Rates(classes []Class) (plus, minus float64) {
	judged, first, deemed := 0, 0, 0
	for _, c := range classes {
		switch c {
		case TestFirst:
			first++
		case DeemedTestFirst:
			deemed++
		case NoImplementation:
			continue
		}
		judged++
	}
	if judged == 0 {
		return 0, 0
	}
	return float64(first+deemed) / float64(judged), float64(first) / float64(judged)
}
