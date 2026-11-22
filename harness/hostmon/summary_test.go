package hostmon_test

import (
	"reflect"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/hostmon"
)

// samples makes a sample every 10 seconds from epoch 0 with the pressure
// levels and the cumulative swapins; the PID is 1.
func samples(pressure []int, swapins []int64) []hostmon.Sample {
	out := make([]hostmon.Sample, len(pressure))
	for i := range pressure {
		out[i] = hostmon.Sample{Epoch: int64(10 * i), Pressure: pressure[i], VMPID: "1"}
		if swapins != nil {
			out[i].Swapins = swapins[i]
		}
	}
	return out
}

func TestSummarize_shouldCountTheSecondsAtPressureLevel2OrMoreInTheInterval(t *testing.T) {
	// setup: level 2 from 10 to 30 and level 4 from 40 to 50; the interval
	// cuts the first and the last.
	s := samples([]int{1, 2, 2, 1, 4, 1}, nil)

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 15, End: 45}, s, nil)

	// verify
	if got.PressureSeconds != 20 {
		t.Errorf("PressureSeconds = %v, want 20", got.PressureSeconds)
	}
}

func TestSummarize_shouldCountAnIntervalOfOver30SecondsBetweenRowsAsAGap(t *testing.T) {
	// setup: rows at 0, 10, 60 and 70, all at level 2.
	s := []hostmon.Sample{{Epoch: 0, Pressure: 2}, {Epoch: 10, Pressure: 2}, {Epoch: 60, Pressure: 2}, {Epoch: 70, Pressure: 2}}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 70}, s, nil)

	// verify: the 50 seconds without a row are a gap, not pressure.
	if got.GapSeconds != 50 || got.PressureSeconds != 20 {
		t.Errorf("GapSeconds = %v, PressureSeconds = %v, want 50 and 20", got.GapSeconds, got.PressureSeconds)
	}
}

func TestSummarize_shouldCountTheTimeOver30SecondsBeforeTheFirstAndAfterTheLastRowAsAGap(t *testing.T) {
	// setup
	s := samples([]int{1, 1}, nil)

	// exercise: 50 seconds before the first row and 50 after the last.
	got := hostmon.Summarize(hostmon.Interval{Start: -50, End: 60}, s, nil)

	// verify
	if got.GapSeconds != 40 {
		t.Errorf("GapSeconds = %v, want 40", got.GapSeconds)
	}
}

func TestSummarize_shouldCountTheWholeIntervalAsAGapWithoutRows(t *testing.T) {
	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 100, End: 200}, nil, nil)

	// verify
	if got.GapSeconds != 100 || got.Samples != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestSummarize_shouldTakeTheMaximumSwapAndTheMinimumFreeSpaceOfTheRowsInTheInterval(t *testing.T) {
	// setup: the first and the last row are outside the interval.
	s := []hostmon.Sample{
		{Epoch: 0, SwapUsedMB: 9000, RootFreeKB: 1, HasRootFree: true},
		{Epoch: 10, SwapUsedMB: 2000, RootFreeKB: 500, HasRootFree: true},
		{Epoch: 20, SwapUsedMB: 3000},
		{Epoch: 30, SwapUsedMB: 2500, RootFreeKB: 400, HasRootFree: true},
		{Epoch: 40, SwapUsedMB: 9000, RootFreeKB: 1, HasRootFree: true},
	}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 5, End: 35}, s, nil)

	// verify
	if got.Samples != 3 || got.SwapMaxMB != 3000 || got.RootFreeMinKB != 400 || !got.HasRootFree {
		t.Errorf("got %+v", got)
	}
}

func TestSummarize_shouldTakeTheFastestSwapinsAndTheLongestRunAt1000PagesPerSecond(t *testing.T) {
	// setup: 2000, 2000, 500 and 2000 pages per second.
	s := samples([]int{1, 1, 1, 1, 1}, []int64{0, 20000, 40000, 45000, 65000})
	cases := map[string]struct {
		iv  hostmon.Interval
		run float64
	}{
		"the whole":         {hostmon.Interval{Start: 0, End: 40}, 20},
		"cutting the first": {hostmon.Interval{Start: 15, End: 40}, 10},
		"cutting both ends": {hostmon.Interval{Start: 15, End: 35}, 5},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got := hostmon.Summarize(c.iv, s, nil)

			// verify
			if got.SwapinMaxRate != 2000 || got.SwapinRunSeconds != c.run {
				t.Errorf("SwapinMaxRate = %v, SwapinRunSeconds = %v, want 2000 and %v", got.SwapinMaxRate, got.SwapinRunSeconds, c.run)
			}
		})
	}
}

func TestSummarize_shouldNotTakeASwapinRateOverAGapOrAReset(t *testing.T) {
	// setup: 50 seconds without a row, then a reset of the counter (a restart
	// of the host).
	s := []hostmon.Sample{{Epoch: 0, Swapins: 0}, {Epoch: 50, Swapins: 500000}, {Epoch: 60, Swapins: 10}, {Epoch: 70, Swapins: 20}}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 70}, s, nil)

	// verify
	if got.SwapinMaxRate != 1 || got.SwapinRunSeconds != 0 {
		t.Errorf("SwapinMaxRate = %v, SwapinRunSeconds = %v, want 1 and 0", got.SwapinMaxRate, got.SwapinRunSeconds)
	}
}

func TestSummarize_shouldCountTheEventsInTheInterval(t *testing.T) {
	// setup
	ev := []hostmon.Event{{Epoch: 4, Action: "oom"}, {Epoch: 5, Action: "oom"}, {Epoch: 6, Action: "die"}, {Epoch: 7, Action: "die"}, {Epoch: 20, Action: "die"}}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 5, End: 10}, nil, ev)

	// verify
	if got.OOM != 1 || got.Die != 2 {
		t.Errorf("OOM = %d, Die = %d, want 1 and 2", got.OOM, got.Die)
	}
}

func TestSummarize_shouldTellAChangeOfTheVirtualMachineAfterItFirstRuns(t *testing.T) {
	// setup
	cases := map[string]struct {
		pids    []string
		changed bool
	}{
		"started in the interval": {[]string{"", "1", "1"}, false},
		"the same":                {[]string{"1", "1"}, false},
		"restarted":               {[]string{"1", "2"}, true},
		"ended":                   {[]string{"1", ""}, true},
		"never ran":               {[]string{"", ""}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := make([]hostmon.Sample, len(c.pids))
			for i, p := range c.pids {
				s[i] = hostmon.Sample{Epoch: int64(10 * i), VMPID: p}
			}

			// exercise
			got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 100}, s, nil)

			// verify
			if got.VMPIDChanged != c.changed {
				t.Errorf("VMPIDChanged = %v, want %v", got.VMPIDChanged, c.changed)
			}
		})
	}
}

func TestExceeded_shouldNameEachCriterionTheSummaryCrosses(t *testing.T) {
	// setup
	cases := map[string]struct {
		s    hostmon.Summary
		want []string
	}{
		"none at the bounds": {hostmon.Summary{PressureSeconds: 60, SwapinRunSeconds: 59, RootFreeMinKB: 19531250, HasRootFree: true}, nil},
		"pressure":           {hostmon.Summary{PressureSeconds: 61}, []string{"pressure"}},
		"swapins":            {hostmon.Summary{SwapinRunSeconds: 60}, []string{"swapins"}},
		"vm":                 {hostmon.Summary{VMPIDChanged: true}, []string{"vm-pid"}},
		"oom":                {hostmon.Summary{OOM: 1, Die: 3}, []string{"oom"}},
		"disk":               {hostmon.Summary{RootFreeMinKB: 19531249, HasRootFree: true}, []string{"disk"}},
		"all": {hostmon.Summary{PressureSeconds: 100, SwapinRunSeconds: 100, VMPIDChanged: true, OOM: 2, RootFreeMinKB: 1, HasRootFree: true},
			[]string{"pressure", "swapins", "vm-pid", "oom", "disk"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got := c.s.Exceeded()

			// verify
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestSummarize_shouldCountARowAtTheEndOfTheInterval(t *testing.T) {
	// setup: the only row in the interval is at its end.
	s := []hostmon.Sample{{Epoch: 0, SwapUsedMB: 1}, {Epoch: 10, SwapUsedMB: 7}}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 5, End: 10}, s, nil)

	// verify
	if got.Samples != 1 || got.SwapMaxMB != 7 {
		t.Errorf("Samples = %d, SwapMaxMB = %v; want 1 and 7", got.Samples, got.SwapMaxMB)
	}
}

func TestSummarize_shouldNotCountRowsExactly30SecondsApartAsAGap(t *testing.T) {
	// setup: rows 30 seconds apart at level 2.
	s := []hostmon.Sample{{Epoch: 0, Pressure: 2}, {Epoch: 30, Pressure: 2}}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 30}, s, nil)

	// verify
	if got.GapSeconds != 0 || got.PressureSeconds != 30 {
		t.Errorf("GapSeconds = %v, PressureSeconds = %v; want 0 and 30", got.GapSeconds, got.PressureSeconds)
	}
}

func TestSummarize_shouldNotTakeASwapinRateOutsideTheInterval(t *testing.T) {
	// setup: 50,000 pages from 0 to 10, before the interval.
	s := samples([]int{1, 1, 1}, []int64{0, 50000, 50000})

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 10, End: 20}, s, nil)

	// verify
	if got.SwapinMaxRate != 0 {
		t.Errorf("SwapinMaxRate = %v, want 0", got.SwapinMaxRate)
	}
}

func TestSummarize_shouldCountARateOfExactly1000PagesPerSecondInTheRun(t *testing.T) {
	// setup: 10,000 pages every 10 seconds.
	s := samples([]int{1, 1, 1}, []int64{0, 10000, 20000})

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 20}, s, nil)

	// verify
	if got.SwapinRunSeconds != 20 {
		t.Errorf("SwapinRunSeconds = %v, want 20", got.SwapinRunSeconds)
	}
}
