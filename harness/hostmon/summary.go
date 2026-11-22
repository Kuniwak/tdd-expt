package hostmon

import "math"

// Criteria of assumptions-goal2.md G45. The report only marks a crossing; how
// a pair that crosses one is treated is the user's decision.
const (
	// MaxGapSeconds is the longest interval between rows that counts as
	// recorded; a longer one is a gap.
	MaxGapSeconds = 30
	// PressureSecondsLimit: more than this many seconds at level 2 or more.
	PressureSecondsLimit = 60
	// SwapinRate and SwapinRunLimit: swapins at SwapinRate pages per second
	// or faster for SwapinRunLimit seconds or longer.
	SwapinRate     = 1000
	SwapinRunLimit = 60
	// RootFreeLimitKB: less than 20 GB (20 * 10^9 bytes) free on /.
	RootFreeLimitKB = 20e9 / 1024
)

// Interval is the time of an attempt, in epoch seconds.
type Interval struct{ Start, End int64 }

// Summary is the host's memory over an interval.
type Summary struct {
	Samples          int     // rows in the interval
	PressureSeconds  float64 // seconds at pressure level 2 or more
	SwapMaxMB        float64 // largest swap use of the rows in the interval
	SwapinMaxRate    float64 // fastest swapins, pages per second
	SwapinRunSeconds float64 // longest run at SwapinRate or faster
	OOM, Die         int     // Docker events in the interval
	VMPIDChanged     bool    // the virtual machine changed or ended after it first ran
	RootFreeMinKB    int64   // least free space of / in the interval
	HasRootFree      bool    // false when no row in the interval has it
	GapSeconds       float64 // time without a row for more than MaxGapSeconds
}

// overlap is the length of [a, b] inside the interval.
func (iv Interval) overlap(a, b float64) float64 {
	return math.Max(0, math.Min(b, float64(iv.End))-math.Max(a, float64(iv.Start)))
}

func (iv Interval) contains(t int64) bool { return iv.Start <= t && t <= iv.End }

// Summarize summarizes the samples and events (each sorted by time) over the
// interval. Between two rows at most MaxGapSeconds apart, the earlier row's
// pressure holds and the swapins grow at an even rate; a longer interval
// between rows is a gap. Before the first row and after the last, the time
// more than MaxGapSeconds away from the row is a gap.
func Summarize(iv Interval, samples []Sample, events []Event) Summary {
	var s Summary
	if len(samples) == 0 {
		s.GapSeconds = iv.overlap(math.Inf(-1), math.Inf(1))
	} else {
		s.GapSeconds = iv.overlap(math.Inf(-1), float64(samples[0].Epoch-MaxGapSeconds)) +
			iv.overlap(float64(samples[len(samples)-1].Epoch+MaxGapSeconds), math.Inf(1))
	}
	run := 0.0
	for i := 0; i+1 < len(samples); i++ {
		a, b := samples[i], samples[i+1]
		length := float64(b.Epoch - a.Epoch)
		in := iv.overlap(float64(a.Epoch), float64(b.Epoch))
		if length > MaxGapSeconds {
			s.GapSeconds += in
			run = 0
			continue
		}
		if a.Pressure >= 2 {
			s.PressureSeconds += in
		}
		if length <= 0 || in <= 0 || b.Swapins < a.Swapins {
			run = 0
			continue
		}
		rate := float64(b.Swapins-a.Swapins) / length
		s.SwapinMaxRate = math.Max(s.SwapinMaxRate, rate)
		if rate >= SwapinRate {
			run += in
			s.SwapinRunSeconds = math.Max(s.SwapinRunSeconds, run)
		} else {
			run = 0
		}
	}
	vm := ""
	for _, x := range samples {
		if !iv.contains(x.Epoch) {
			continue
		}
		if s.Samples == 0 || x.SwapUsedMB > s.SwapMaxMB {
			s.SwapMaxMB = x.SwapUsedMB
		}
		s.Samples++
		if x.HasRootFree && (!s.HasRootFree || x.RootFreeKB < s.RootFreeMinKB) {
			s.RootFreeMinKB, s.HasRootFree = x.RootFreeKB, true
		}
		if vm != "" && x.VMPID != vm {
			s.VMPIDChanged = true
		}
		if vm == "" {
			vm = x.VMPID
		}
	}
	for _, e := range events {
		if !iv.contains(e.Epoch) {
			continue
		}
		switch e.Action {
		case "oom":
			s.OOM++
		case "die":
			s.Die++
		}
	}
	return s
}

// Exceeded names the criteria of G45 that the summary crosses, in a fixed
// order: pressure, swapins, vm-pid, oom, disk.
func (s Summary) Exceeded() []string {
	var out []string
	if s.PressureSeconds > PressureSecondsLimit {
		out = append(out, "pressure")
	}
	if s.SwapinRunSeconds >= SwapinRunLimit {
		out = append(out, "swapins")
	}
	if s.VMPIDChanged {
		out = append(out, "vm-pid")
	}
	if s.OOM > 0 {
		out = append(out, "oom")
	}
	if s.HasRootFree && float64(s.RootFreeMinKB) < RootFreeLimitKB {
		out = append(out, "disk")
	}
	return out
}
