package hostmon_test

import (
	"reflect"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/hostmon"
)

func TestAttempts_shouldRunFromTheDirectoryToTheLogLine(t *testing.T) {
	// setup: pair 1 redone once; pair 2's attempt 1 stopped without a log
	// line (a power loss) and was followed by attempt 2; pair 3 stopped last.
	starts := map[hostmon.Key]int64{{Pair: 1, Attempt: 1}: 100, {Pair: 1, Attempt: 2}: 210, {Pair: 2, Attempt: 1}: 400, {Pair: 2, Attempt: 2}: 900, {Pair: 3, Attempt: 1}: 1200}
	logged := []hostmon.Logged{{Key: hostmon.Key{Pair: 1, Attempt: 1}, End: 200}, {Key: hostmon.Key{Pair: 1, Attempt: 2}, End: 300}, {Key: hostmon.Key{Pair: 2, Attempt: 2}, End: 1000}, {Key: hostmon.Key{Pair: 9, Attempt: 1}, End: 5000}}

	// exercise
	got := hostmon.Attempts(starts, logged, 1500)

	// verify: the attempts in the order of their start; one without a log
	// line ends at the next start or at the last row of the record; a log line
	// without a directory is left out.
	want := []hostmon.Attempt{
		{Key: hostmon.Key{Pair: 1, Attempt: 1}, Interval: hostmon.Interval{Start: 100, End: 200}, Logged: true},
		{Key: hostmon.Key{Pair: 1, Attempt: 2}, Interval: hostmon.Interval{Start: 210, End: 300}, Logged: true},
		{Key: hostmon.Key{Pair: 2, Attempt: 1}, Interval: hostmon.Interval{Start: 400, End: 900}},
		{Key: hostmon.Key{Pair: 2, Attempt: 2}, Interval: hostmon.Interval{Start: 900, End: 1000}, Logged: true},
		{Key: hostmon.Key{Pair: 3, Attempt: 1}, Interval: hostmon.Interval{Start: 1200, End: 1500}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
