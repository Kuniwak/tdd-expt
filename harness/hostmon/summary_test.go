package hostmon_test

import (
	"math"
	"reflect"
	"slices"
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

func TestSummarize_shouldTakeTheFastestSwapinsInTheInterval(t *testing.T) {
	// setup: 2000, 2000, 500 and 2000 pages per second.
	s := samples([]int{1, 1, 1, 1, 1}, []int64{0, 20000, 40000, 45000, 65000})
	cases := map[string]struct {
		iv   hostmon.Interval
		rate float64
	}{
		"the whole":          {hostmon.Interval{Start: 0, End: 40}, 2000},
		"only the slow part": {hostmon.Interval{Start: 22, End: 28}, 500},
		"cutting both ends":  {hostmon.Interval{Start: 15, End: 35}, 2000},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got := hostmon.Summarize(c.iv, s, nil)

			// verify
			if got.SwapinMaxRate != c.rate {
				t.Errorf("SwapinMaxRate = %v, want %v", got.SwapinMaxRate, c.rate)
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
	if got.SwapinMaxRate != 1 {
		t.Errorf("SwapinMaxRate = %v, want 1", got.SwapinMaxRate)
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

func TestExceeded_shouldNameEachConditionThatHappened(t *testing.T) {
	// setup
	cases := map[string]struct {
		s    hostmon.Summary
		want []string
	}{
		"none":     {hostmon.Summary{PressureMax: 1, PressureSeconds: 1000, SwapinMaxRate: 1e6, RootFreeMinKB: 1, HasRootFree: true, Die: 3, VMMemMaxPct: 89.9, HasVMMem: true}, nil},
		"vm-mem":   {hostmon.Summary{VMMemReached: true}, []string{"vm-mem"}},
		"pressure": {hostmon.Summary{PressureMax: 2}, []string{"pressure"}},
		"oom":      {hostmon.Summary{OOM: 1}, []string{"oom"}},
		"vm-pid":   {hostmon.Summary{VMPIDChanged: true}, []string{"vm-pid"}},
		"all": {hostmon.Summary{VMMemReached: true, PressureMax: 4, OOM: 2, VMPIDChanged: true},
			[]string{"vm-mem", "pressure", "oom", "vm-pid"}},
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

func TestSummarize_shouldMarkARowInTheIntervalThatReaches90PercentOfTheAllocation(t *testing.T) {
	// setup: a row before the interval at 100%, and the row of the case at
	// 10 in the interval.
	before := hostmon.Sample{Epoch: 0, DockerMemMiB: 1000, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true}
	cases := map[string]struct {
		row     hostmon.Sample
		reached bool
		has     bool
		pct     float64
	}{
		"exactly 90%":       {hostmon.Sample{Epoch: 10, DockerMemMiB: 900, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true}, true, true, 90},
		"short of 90%":      {hostmon.Sample{Epoch: 10, DockerMemMiB: 899.9, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true}, false, true, 89.99},
		"no allocation":     {hostmon.Sample{Epoch: 10, DockerMemMiB: 5000, HasDockerMem: true}, false, false, 0},
		"a zero allocation": {hostmon.Sample{Epoch: 10, DockerMemMiB: 100, HasDockerMem: true, HasVMMemTotal: true}, false, false, 0},
		"no docker sum":     {hostmon.Sample{Epoch: 10, VMMemTotalMiB: 1000, HasVMMemTotal: true}, false, false, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got := hostmon.Summarize(hostmon.Interval{Start: 5, End: 15}, []hostmon.Sample{before, c.row}, nil)

			// verify
			if got.VMMemReached != c.reached || got.HasVMMem != c.has || math.Abs(got.VMMemMaxPct-c.pct) > 1e-9 {
				t.Errorf("VMMemReached = %v, HasVMMem = %v, VMMemMaxPct = %v; want %v, %v, %v", got.VMMemReached, got.HasVMMem, got.VMMemMaxPct, c.reached, c.has, c.pct)
			}
		})
	}
}

func TestSummarize_shouldTakeTheLargestShareOfTheAllocationInTheInterval(t *testing.T) {
	// setup
	s := []hostmon.Sample{
		{Epoch: 10, DockerMemMiB: 500, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true},
		{Epoch: 20, DockerMemMiB: 700, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true},
		{Epoch: 30, DockerMemMiB: 600, HasDockerMem: true, VMMemTotalMiB: 1000, HasVMMemTotal: true},
	}

	// exercise
	got := hostmon.Summarize(hostmon.Interval{Start: 0, End: 40}, s, nil)

	// verify
	if got.VMMemMaxPct != 70 || got.VMMemReached {
		t.Errorf("VMMemMaxPct = %v, VMMemReached = %v; want 70 and false", got.VMMemMaxPct, got.VMMemReached)
	}
}

func TestSummarize_shouldTakeTheHighestPressureLevelOfTheRowsInTheInterval(t *testing.T) {
	// setup: a single row at level 2 in the interval; level 4 before it.
	cases := map[string]struct {
		pressure []int
		max      int
		marked   bool
	}{
		"a single row at level 2": {[]int{4, 1, 2, 1}, 2, true},
		"only level 1":            {[]int{4, 1, 1, 1}, 1, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// exercise
			got := hostmon.Summarize(hostmon.Interval{Start: 10, End: 30}, samples(c.pressure, nil), nil)

			// verify
			if got.PressureMax != c.max || slices.Contains(got.Exceeded(), "pressure") != c.marked {
				t.Errorf("PressureMax = %d, Exceeded = %v; want %d and marked %v", got.PressureMax, got.Exceeded(), c.max, c.marked)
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
