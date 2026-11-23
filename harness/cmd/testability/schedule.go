package main

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// pairDir matches the pair directory in the path of a record.
var pairDir = regexp.MustCompile(`pair([0-9]+)/attempt`)

// pairOf returns the pair number in the path of a record, or -1.
func pairOf(rec string) int {
	m := pairDir.FindStringSubmatch(rec)
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return -1
	}
	return n
}

// errStopped is what measuring a record returns when it reached the stop
// time between two of its stages.
var errStopped = errors.New("testability: stopped at the stop time")

// stopped reports whether no more measurement starts at now: at or after
// stopAt, unless stopAt is zero.
func stopped(now, stopAt time.Time) bool {
	return !stopAt.IsZero() && !now.Before(stopAt)
}

// stageStep is what the measurement of a record does at one of its stage
// ends.
type stageStep int

const (
	measureStage stageStep = iota
	skipStage
	stopRecord
)

// stepAt returns the step at stage end k at now: a stage outside only, when
// only is given, is skipped, and no stage starts at or after stopAt (DR-116,
// decision 2), which stops the record.
func stepAt(k int, only []int, now, stopAt time.Time) stageStep {
	if len(only) > 0 && !slices.Contains(only, k) {
		return skipStage
	}
	if stopped(now, stopAt) {
		return stopRecord
	}
	return measureStage
}

// schedule measures the records in the order of their pair numbers, the
// two records of a pair in the order given, and starts none at or after
// stopAt (DR-116, decision 2: the measurement stops three days before the
// deadline, and the pairs not measured are missing). A zero stopAt never
// stops. A record whose measuring returns errStopped stopped between its
// stages and is left with the rest. It returns the records left, fully or
// partly unmeasured, and stops at the first error.
func schedule(recs []string, stopAt time.Time, now func() time.Time, measure func(string) error) ([]string, error) {
	ordered := slices.Clone(recs)
	slices.SortStableFunc(ordered, func(a, b string) int { return pairOf(a) - pairOf(b) })
	for i, rec := range ordered {
		if stopped(now(), stopAt) {
			return ordered[i:], nil
		}
		if err := measure(rec); errors.Is(err, errStopped) {
			return ordered[i:], nil
		} else if err != nil {
			return ordered[i:], err
		}
	}
	return nil, nil
}

// unmeasuredPairs counts the pairs with a record left unmeasured.
func unmeasuredPairs(left []string) int {
	pairs := map[int]bool{}
	for _, rec := range left {
		pairs[pairOf(rec)] = true
	}
	return len(pairs)
}

// stopTime returns the start of the day, in local time, or the zero time
// for an empty day.
func stopTime(day string) (time.Time, error) {
	if day == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation("2006-01-02", day, time.Local)
}
