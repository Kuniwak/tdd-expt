package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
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
// only is given, or measured before (a row of testability.jsonl; G119) is
// skipped, and no stage starts at or after stopAt (DR-116, decision 2),
// which stops the record.
func stepAt(k int, only []int, measured map[int]bool, now, stopAt time.Time) stageStep {
	if len(only) > 0 && !slices.Contains(only, k) || measured[k] {
		return skipStage
	}
	if stopped(now, stopAt) {
		return stopRecord
	}
	return measureStage
}

// measuredStages returns the stages of the rows of testability.jsonl at
// path, which the measurement of a record writes after each stage: running
// the tool again starts at the stages not yet measured (G119). A line that
// is not a row, cut while it was written, is not a stage measured.
func measuredStages(path string) (map[int]bool, error) {
	out := map[int]bool{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		var row struct {
			Stage *int `json:"stage"`
		}
		if json.Unmarshal([]byte(line), &row) == nil && row.Stage != nil {
			out[*row.Stage] = true
		}
	}
	return out, nil
}

// openRows opens testability.jsonl at path to append rows, after a line
// break if its last line was cut while it was written.
func openRows(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return f, err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, st.Size()-1); err != nil {
		f.Close()
		return nil, err
	}
	if last[0] != '\n' {
		if _, err := f.Write([]byte("\n")); err != nil {
			f.Close()
			return nil, err
		}
	}
	return f, nil
}

// schedule measures the records in the order of their pair numbers, the
// two records of a pair in the order given, and starts none at or after
// stopAt (DR-116, decision 2: the measurement stops three days before the
// deadline, and the pairs not measured are missing). A zero stopAt never
// stops. A record whose measuring returns errStopped stopped between its
// stages and is left with the rest. A record whose measuring returns any
// other error is missing for its pair from the stage that failed on, and
// the measurement goes on to the next record (assumption G118). It returns the records left, fully or
// partly unmeasured, at the stop time, and the records that failed.
func schedule(recs []string, stopAt time.Time, now func() time.Time, measure func(string) error) (left, failed []string) {
	ordered := slices.Clone(recs)
	slices.SortStableFunc(ordered, func(a, b string) int { return pairOf(a) - pairOf(b) })
	for i, rec := range ordered {
		if stopped(now(), stopAt) {
			return ordered[i:], failed
		}
		if err := measure(rec); errors.Is(err, errStopped) {
			return ordered[i:], failed
		} else if err != nil {
			failed = append(failed, rec)
		}
	}
	return nil, failed
}

// errorFile is the file in a record that keeps the error its measurement
// failed with, without the record's path or group (G42).
const errorFile = "testability-error.txt"

// once measures a record unless its measurement failed before: the stages of
// a record that failed, from the stage that failed on, are missing for its
// pair, and running the tool again leaves them so (assumption G118). The error, other than a stop, is kept in errorFile.
func once(rec string, measure func(string) error) error {
	return onceIn(rec, errorFile, measure)
}

// onceIn is once with the error kept in file.
func onceIn(rec, file string, measure func(string) error) error {
	if b, err := os.ReadFile(filepath.Join(rec, file)); err == nil {
		return fmt.Errorf("failed before: %s", b)
	}
	err := measure(rec)
	if err == nil || errors.Is(err, errStopped) {
		return err
	}
	kept := os.WriteFile(filepath.Join(rec, file), []byte(blind.Error(rec, err).Error()+"\n"), 0o644)
	return blind.Error(rec, errors.Join(err, kept)) // blinding, G42
}

// report counts on w the records that failed and the records left at the
// stop time, and the pairs they belong to, without their names or groups.
// The stages of a record measured before its error or the stop time are
// kept and used; the stages from there on are missing (DR-116, decision 2;
// G112, G118).
func report(w io.Writer, stopAt time.Time, left, failed []string) {
	if len(failed) > 0 {
		fmt.Fprintf(w, "testability: %d records of %d pairs failed with an error (missing from the stage that failed on)\n", len(failed), unmeasuredPairs(failed))
	}
	if len(left) > 0 {
		fmt.Fprintf(w, "testability: stopped at %s: %d records of %d pairs not measured (missing)\n", stopAt.Format("2006-01-02"), len(left), unmeasuredPairs(left))
	}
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
