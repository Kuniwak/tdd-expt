package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	left, failed := schedule(recs, time.Time{}, time.Now, func(rec string) error { measured = append(measured, rec); return nil })

	// assert
	want := []string{recs[3], recs[1], recs[2], recs[0]}
	if len(failed) != 0 || len(left) != 0 || !slices.Equal(measured, want) {
		t.Errorf("want %v measured, got %v, %v left, %v failed", want, measured, left, failed)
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
	left, failed := schedule(recs, start.Add(10*time.Hour), func() time.Time { return clock },
		func(rec string) error { measured = append(measured, rec); clock = clock.Add(8 * time.Hour); return nil })

	// assert: the second record starts at 8 hours, before the stop; the
	// third would start at 16 hours
	if len(failed) != 0 || !slices.Equal(measured, recs[:2]) || !slices.Equal(left, recs[2:]) {
		t.Errorf("want %v measured and %v left, got %v and %v, %v failed", recs[:2], recs[2:], measured, left, failed)
	}
}

func TestSchedule_shouldGoOnAfterAnErrorAndReturnTheRecordsThatFailed(t *testing.T) {
	// setup: the record of pair 1 fails; it is missing for its pair, and
	// the measurement goes on to pair 2
	recs := []string{"r/pair1/attempt1/a", "r/pair2/attempt1/b"}
	var measured []string

	// execute
	left, failed := schedule(recs, time.Time{}, time.Now, func(rec string) error {
		measured = append(measured, rec)
		if rec == recs[0] {
			return errors.New("broken")
		}
		return nil
	})

	// assert
	if !slices.Equal(measured, recs) || len(left) != 0 || !slices.Equal(failed, recs[:1]) {
		t.Errorf("want both measured and %v failed, got %v measured, %v left, %v failed", recs[:1], measured, left, failed)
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
	left, failed := schedule(recs, time.Time{}, time.Now, func(string) error {
		n++
		if n == 2 {
			return errStopped
		}
		return nil
	})

	// assert
	if len(failed) != 0 || !slices.Equal(left, recs[1:]) || n != 2 {
		t.Errorf("want %v left after 2 records, got %v after %d, %v failed", recs[1:], left, n, failed)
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
	got := stepAt(5, []int{19, 28}, nil, at.Add(time.Hour), at)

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
		got := stepAt(19, c.only, nil, c.now, at)

		// assert
		if got != c.want {
			t.Errorf("stepAt(19, %v, %v): want %v, got %v", c.only, c.now, c.want, got)
		}
	}
}

func TestStepAt_shouldMeasureEveryStageWithoutAStopTime(t *testing.T) {
	// execute
	got := stepAt(43, nil, nil, time.Date(2030, 1, 1, 0, 0, 0, 0, time.Local), time.Time{})

	// assert
	if got != measureStage {
		t.Errorf("want stage 43 measured, got %v", got)
	}
}

func TestOnce_shouldKeepTheErrorOfARecordAndNotMeasureItAgain(t *testing.T) {
	// setup: a record whose measurement fails; a second run of the tool
	// leaves it missing instead of measuring it again
	rec := filepath.Join(t.TempDir(), "pair1001", "attempt1", "0a1b2c3d4e5f")
	if err := os.MkdirAll(rec, 0o755); err != nil {
		t.Fatal(err)
	}
	n := 0
	measure := func(string) error { n++; return errors.New("open " + rec + "/x: broken") }

	// execute
	first := once(rec, measure)
	second := once(rec, measure)

	// assert
	if first == nil || second == nil || n != 1 {
		t.Errorf("want two errors after one measurement, got %v, %v after %d", first, second, n)
	}
	b, err := os.ReadFile(filepath.Join(rec, errorFile))
	if err != nil || strings.Contains(string(b), rec) || !strings.Contains(string(b), "broken") {
		t.Errorf("want the error kept without the record's path, got %q, %v", b, err)
	}
}

func TestOnce_shouldNotKeepAStop(t *testing.T) {
	// setup
	rec := t.TempDir()

	// execute
	err := once(rec, func(string) error { return errStopped })

	// assert
	if !errors.Is(err, errStopped) {
		t.Errorf("want the stop, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(rec, errorFile)); !os.IsNotExist(err) {
		t.Errorf("want no error kept for a stop, got %v", err)
	}
}

func TestReport_shouldCountTheFailedAndLeftRecordsWithoutNames(t *testing.T) {
	// setup
	var b strings.Builder
	stop := time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)

	// execute
	report(&b, stop, []string{"r/pair1003/attempt1/c", "r/pair1003/attempt1/d"}, []string{"r/pair1001/attempt1/a", "r/pair1001/attempt1/b", "r/pair1002/attempt1/e"})

	// assert
	got := b.String()
	want := "testability: 3 records of 2 pairs failed with an error (missing from the stage that failed on)\n" +
		"testability: stopped at 2026-12-18: 2 records of 1 pairs not measured (missing)\n"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestReport_shouldPrintNothingWhenAllWereMeasured(t *testing.T) {
	// setup
	var b strings.Builder

	// execute
	report(&b, time.Time{}, nil, nil)

	// assert
	if b.Len() != 0 {
		t.Errorf("want nothing, got %q", b.String())
	}
}

func TestMeasuredStages_shouldReadTheStagesOfTheRowsWritten(t *testing.T) {
	// setup: two stages measured before the tool stopped; the last line
	// was cut while it was written
	path := filepath.Join(t.TempDir(), "testability.jsonl")
	if err := os.WriteFile(path, []byte(`{"stage":4,"framework":"vitest"}`+"\n"+`{"stage":19}`+"\n"+`{"stage":28,"fra`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := measuredStages(path)

	// assert
	if err != nil || len(got) != 2 || !got[4] || !got[19] {
		t.Errorf("want stages 4 and 19, got %v, %v", got, err)
	}
}

func TestMeasuredStages_shouldBeEmptyWithoutTheFile(t *testing.T) {
	// execute
	got, err := measuredStages(filepath.Join(t.TempDir(), "testability.jsonl"))

	// assert
	if err != nil || len(got) != 0 {
		t.Errorf("want no stage, got %v, %v", got, err)
	}
}

func TestStepAt_shouldSkipAStageMeasuredBefore(t *testing.T) {
	// execute
	got := stepAt(19, nil, map[int]bool{19: true}, time.Now(), time.Time{})

	// assert
	if got != skipStage {
		t.Errorf("want stage 19 skipped, got %v", got)
	}
}

func TestOpenRows_shouldStartANewLineAfterALineCutWhileWritten(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), "testability.jsonl")
	if err := os.WriteFile(path, []byte(`{"stage":4}`+"\n"+`{"stage":28,"fra`), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	f, err := openRows(path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"stage":28}` + "\n")
	f.Close()

	// assert
	got, err := measuredStages(path)
	if err != nil || !got[4] || !got[28] {
		t.Errorf("want stages 4 and 28, got %v, %v", got, err)
	}
}
