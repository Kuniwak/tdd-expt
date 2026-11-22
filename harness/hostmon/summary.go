package hostmon

import "math"

// MaxGapSeconds is the longest interval between rows that counts as
// recorded; a longer one is a gap.
const MaxGapSeconds = 30

// VMMemShare is the share of the virtual machine's memory at which the
// containers' memory marks a pair (assumptions-goal2.md G45): near it, one
// attempt of the pair can harm the other.
const VMMemShare = 0.9

// Interval is the time of an attempt, in epoch seconds.
type Interval struct{ Start, End int64 }

// Summary is the host's memory over an interval.
type Summary struct {
	Samples         int     // rows in the interval
	PressureMax     int     // highest pressure level of the rows in the interval
	PressureSeconds float64 // seconds at pressure level 2 or more
	VMMemMaxPct     float64 // largest share of the virtual machine's memory the containers use, in %
	HasVMMem        bool    // false when no row in the interval has both values
	VMMemReached    bool    // a row in the interval reached VMMemShare
	SwapMaxMB       float64 // largest swap use of the rows in the interval
	SwapinMaxRate   float64 // fastest swapins, pages per second
	OOM, Die        int     // Docker events in the interval
	VMPIDChanged    bool    // the virtual machine changed or ended after it first ran
	RootFreeMinKB   int64   // least free space of / in the interval
	HasRootFree     bool    // false when no row in the interval has it
	GapSeconds      float64 // time without a row for more than MaxGapSeconds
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
// more than MaxGapSeconds away from the row is a gap. The highest pressure
// level and the share of the virtual machine's memory come only from the rows
// in the interval.
func Summarize(iv Interval, samples []Sample, events []Event) Summary {
	var s Summary
	if len(samples) == 0 {
		s.GapSeconds = iv.overlap(math.Inf(-1), math.Inf(1))
	} else {
		s.GapSeconds = iv.overlap(math.Inf(-1), float64(samples[0].Epoch-MaxGapSeconds)) +
			iv.overlap(float64(samples[len(samples)-1].Epoch+MaxGapSeconds), math.Inf(1))
	}
	for i := 0; i+1 < len(samples); i++ {
		a, b := samples[i], samples[i+1]
		length := float64(b.Epoch - a.Epoch)
		in := iv.overlap(float64(a.Epoch), float64(b.Epoch))
		if length > MaxGapSeconds {
			s.GapSeconds += in
			continue
		}
		if a.Pressure >= 2 {
			s.PressureSeconds += in
		}
		if length <= 0 || in <= 0 || b.Swapins < a.Swapins {
			continue
		}
		s.SwapinMaxRate = math.Max(s.SwapinMaxRate, float64(b.Swapins-a.Swapins)/length)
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
		s.PressureMax = max(s.PressureMax, x.Pressure)
		if x.HasDockerMem && x.HasVMMemTotal && x.VMMemTotalMiB > 0 {
			s.VMMemMaxPct = math.Max(s.VMMemMaxPct, 100*x.DockerMemMiB/x.VMMemTotalMiB)
			s.HasVMMem = true
			if x.DockerMemMiB >= VMMemShare*x.VMMemTotalMiB {
				s.VMMemReached = true
			}
		}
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

// Exceeded names the conditions of G45 that happened in the interval, in a
// fixed order: vm-mem (the containers reached VMMemShare of the virtual
// machine's memory), pressure (level 2 or more), oom, vm-pid.
func (s Summary) Exceeded() []string {
	var out []string
	if s.VMMemReached {
		out = append(out, "vm-mem")
	}
	if s.PressureMax >= 2 {
		out = append(out, "pressure")
	}
	if s.OOM > 0 {
		out = append(out, "oom")
	}
	if s.VMPIDChanged {
		out = append(out, "vm-pid")
	}
	return out
}
