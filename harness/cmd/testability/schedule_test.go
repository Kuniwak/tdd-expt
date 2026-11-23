package main

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestSchedule_shouldMeasureTheRecordsInTheOrderOfTheirPairs(t *testing.T) {
	// setup: records given out of order; pair 999 comes before pair 1001
	// by number, not by its text, and the two records of a pair keep their
	// order (DR-116, decision 2)
	recs := []string{"runs/main/pair1010/attempt1/aaaaaaaaaaaa", "runs/main/pair1001/attempt2/cccccccccccc",
		"runs/main/pair1001/attempt2/bbbbbbbbbbbb", "runs/main/pair999/attempt1/dddddddddddd"}
	var measured []string

	// execute
	left, err := schedule(recs, time.Time{}, time.Now, func(rec string) error { measured = append(measured, rec); return nil })

	// assert
	want := []string{recs[3], recs[1], recs[2], recs[0]}
	if err != nil || len(left) != 0 || !slices.Equal(measured, want) {
		t.Errorf("want %v measured, got %v, %v left, %v", want, measured, left, err)
	}
}

func TestSchedule_shouldNotStartARecordAtOrAfterTheStopTime(t *testing.T) {
	// setup: each record takes 8 hours on a fake clock; the measurement
	// stops 10 hours after it starts (three days before the deadline)
	start := time.Date(2026, 12, 17, 14, 0, 0, 0, time.Local)
	clock := start
	recs := []string{"r/pair1001/attempt1/a", "r/pair1001/attempt1/b", "r/pair1002/attempt1/c", "r/pair1002/attempt1/d"}
	var measured []string

	// execute
	left, err := schedule(recs, start.Add(10*time.Hour), func() time.Time { return clock },
		func(rec string) error { measured = append(measured, rec); clock = clock.Add(8 * time.Hour); return nil })

	// assert: the second record starts at 8 hours, before the stop; the
	// third would start at 16 hours
	if err != nil || !slices.Equal(measured, recs[:2]) || !slices.Equal(left, recs[2:]) {
		t.Errorf("want %v measured and %v left, got %v and %v, %v", recs[:2], recs[2:], measured, left, err)
	}
}

func TestSchedule_shouldStopAtTheFirstError(t *testing.T) {
	// setup
	recs := []string{"r/pair1/attempt1/a", "r/pair2/attempt1/b"}
	n := 0

	// execute
	_, err := schedule(recs, time.Time{}, time.Now, func(string) error { n++; return errors.New("broken") })

	// assert
	if err == nil || n != 1 {
		t.Errorf("want the first error after one record, got %v after %d", err, n)
	}
}

func TestUnmeasuredPairs_shouldCountAPairWithAnyRecordLeft(t *testing.T) {
	// execute
	got := unmeasuredPairs([]string{"r/pair1002/attempt1/b", "r/pair1003/attempt1/c", "r/pair1003/attempt1/d"})

	// assert
	if got != 2 {
		t.Errorf("want 2 pairs, got %d", got)
	}
}

func TestStopTime_shouldBeTheStartOfTheDayInLocalTime(t *testing.T) {
	// execute
	got, err := stopTime("2026-12-18")

	// assert
	if err != nil || !got.Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)) {
		t.Errorf("want local midnight of 2026-12-18, got %v, %v", got, err)
	}
	if z, err := stopTime(""); err != nil || !z.IsZero() {
		t.Errorf("want no stop without a day, got %v, %v", z, err)
	}
	if _, err := stopTime("18 Dec"); err == nil {
		t.Error("want an error for a day not in YYYY-MM-DD")
	}
}

func TestSchedule_shouldLeaveARecordStoppedWithinItsStages(t *testing.T) {
	// setup: the second record reaches the stop time between its stages
	// and stops (errStopped); it is left with the third
	recs := []string{"r/pair1/attempt1/a", "r/pair1/attempt1/b", "r/pair2/attempt1/c"}
	n := 0

	// execute
	left, err := schedule(recs, time.Time{}, time.Now, func(string) error {
		n++
		if n == 2 {
			return errStopped
		}
		return nil
	})

	// assert
	if err != nil || !slices.Equal(left, recs[1:]) || n != 2 {
		t.Errorf("want %v left after 2 records, got %v after %d, %v", recs[1:], left, n, err)
	}
}

func TestStopped_shouldStopAtOrAfterTheStopTimeOnly(t *testing.T) {
	at := time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)
	for _, c := range []struct {
		now  time.Time
		stop time.Time
		want bool
	}{
		{at.Add(-time.Second), at, false},
		{at, at, true},
		{at.Add(time.Hour), at, true},
		{at.Add(time.Hour), time.Time{}, false},
	} {
		if got := stopped(c.now, c.stop); got != c.want {
			t.Errorf("stopped(%v, %v): want %v, got %v", c.now, c.stop, c.want, got)
		}
	}
}

func TestPairOf_shouldReadThePairNumberOrMinusOne(t *testing.T) {
	for rec, want := range map[string]int{
		"runs/main/pair1001/attempt2/aaaaaaaaaaaa": 1001,
		"runs/calibration/T":                       -1,
		"r/pair99999999999999999999/attempt1/a":    -1,
	} {
		if got := pairOf(rec); got != want {
			t.Errorf("pairOf(%q): want %d, got %d", rec, want, got)
		}
	}
}

func TestStepAt_shouldSkipAStageOutsideTheGivenStages(t *testing.T) {
	// setup: the stop time has passed, but the stage is not measured anyway
	at := time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)

	// execute
	got := stepAt(5, []int{19, 28}, at.Add(time.Hour), at)

	// assert
	if got != skipStage {
		t.Errorf("want stage 5 skipped, got %v", got)
	}
}

func TestStepAt_shouldStopTheRecordAtOrAfterTheStopTime(t *testing.T) {
	at := time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)
	for _, c := range []struct {
		only []int
		now  time.Time
		want stageStep
	}{
		{nil, at.Add(-time.Second), measureStage},
		{nil, at, stopRecord},
		{[]int{19}, at.Add(-time.Second), measureStage},
		{[]int{19}, at, stopRecord},
	} {
		// execute
		got := stepAt(19, c.only, c.now, at)

		// assert
		if got != c.want {
			t.Errorf("stepAt(19, %v, %v): want %v, got %v", c.only, c.now, c.want, got)
		}
	}
}

func TestStepAt_shouldMeasureEveryStageWithoutAStopTime(t *testing.T) {
	// execute
	got := stepAt(43, nil, time.Date(2030, 1, 1, 0, 0, 0, 0, time.Local), time.Time{})

	// assert
	if got != measureStage {
		t.Errorf("want stage 43 measured, got %v", got)
	}
}
