package hostmon_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/hostmon"
)

func TestParseMem_shouldReadTheColumnsTheReportUsesAndLeaveEmptyValuesAbsent(t *testing.T) {
	// setup: a fast row and a slow row of hostmon.sh.
	in := memHeader + "\n" +
		"100\t1\t73\t1640.81\t3072.00\t92633\t500\t600\t700\t\t\t0\t0\t0\t\t\t\t\n" +
		"110\t2\t40\t2048.00\t3072.00\t92633\t900\t600\t700\t64498\t1128880\t1\t0\t2\t876544\t3.2\t151443072\t7934.3\n"

	// exercise
	got, err := hostmon.ParseMem(strings.NewReader(in))

	// verify
	if err != nil {
		t.Fatal(err)
	}
	want := []hostmon.Sample{
		{Epoch: 100, Pressure: 1, SwapUsedMB: 1640.81, Swapins: 500},
		{Epoch: 110, Pressure: 2, SwapUsedMB: 2048, Swapins: 900, VMPID: "64498", RootFreeKB: 151443072, HasRootFree: true,
			DockerMemMiB: 3.2, HasDockerMem: true, VMMemTotalMiB: 7934.3, HasVMMemTotal: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseMem_shouldSkipARowCutByAStopAndRejectABrokenRow(t *testing.T) {
	// setup
	cases := map[string]struct {
		in   string
		rows int
		err  bool
	}{
		"a row cut by a stop":     {memHeader + "\n100\t1\t73\n", 0, false},
		"a non-number epoch":      {memHeader + "\nx\t1\t73\t1\t1\t1\t1\t1\t1\t\t\t0\t0\t0\t\t\t\t\n", 0, true},
		"no header":               {"100\t1\n", 0, true},
		"a non-number allocation": {memHeader + "\n100\t1\t73\t1\t1\t1\t1\t1\t1\t\t\t0\t0\t0\t\t\t\tx\n", 0, true},
		"a non-number docker sum": {memHeader + "\n100\t1\t73\t1\t1\t1\t1\t1\t1\t\t\t0\t0\t0\t\tx\t\t\n", 0, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got, err := hostmon.ParseMem(strings.NewReader(c.in))

			// verify
			if (err != nil) != c.err || len(got) != c.rows {
				t.Errorf("got %d rows, err %v", len(got), err)
			}
		})
	}
}

func TestParseEvents_shouldReadTheTimeAndTheEvent(t *testing.T) {
	// setup
	in := "epoch\tevent\texit_code\n1795386376\tdie\t3\n1795386380\toom\t\n"

	// exercise
	got, err := hostmon.ParseEvents(strings.NewReader(in))

	// verify
	if err != nil {
		t.Fatal(err)
	}
	want := []hostmon.Event{{Epoch: 1795386376, Action: "die"}, {Epoch: 1795386380, Action: "oom"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParsePairsLog_shouldReadTheEndOfEachAttemptWithoutTheRestOfTheLine(t *testing.T) {
	// setup: the current format, a pair recorded as missing, and the format
	// of the early shakedown, whose rest of the line is not read.
	in := "2026-11-22T11:42:39Z pair 1 attempt 1: faults=[none none ] health=ok\n" +
		"2026-11-22T11:47:53Z pair 2 attempt 4: faults=[harness none ] health=ok\n" +
		"2026-11-22T11:47:53Z pair 2: harness-side faults in 4 attempts; recorded as missing\n" +
		"2026-11-22T01:24:50Z pair 3 type a attempt 1: rest\n"

	// exercise
	got, err := hostmon.ParsePairsLog(strings.NewReader(in))

	// verify
	if err != nil {
		t.Fatal(err)
	}
	want := []hostmon.Logged{{Key: hostmon.Key{Pair: 1, Attempt: 1}, End: 1795347759}, {Key: hostmon.Key{Pair: 2, Attempt: 4}, End: 1795348073}, {Key: hostmon.Key{Pair: 3, Attempt: 1}, End: 1795310690}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseMem_shouldNameTheLineOfABrokenRow(t *testing.T) {
	// setup: a good row on line 2 and a broken one on line 3.
	good := "100\t1\t73\t1\t1\t1\t1\t1\t1\t\t\t0\t0\t0\t\t\t\t\n"
	in := memHeader + "\n" + good + "x" + good[3:]

	// exercise
	_, err := hostmon.ParseMem(strings.NewReader(in))

	// verify
	if err == nil || !strings.Contains(err.Error(), "line 3:") {
		t.Errorf("err = %v, want one naming line 3", err)
	}
}
