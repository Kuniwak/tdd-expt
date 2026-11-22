package cost

import (
	"sort"
	"time"
)

// PilotCaps computes the main experiment's caps from the pilot trials'
// per-stage costs (formal-plan.md 1.11): the pooled medians of stages 2..4 (G22),
// both groups together, fitted and extrapolated. A truncated stage's cost
// enters as recorded (assumptions-goal2.md G14). Stage 1 gets its own pooled
// median (G34). It panics when stage 1 or a stage of 2..4 has no cost.
func PilotCaps(trials []map[int]Cost) Caps {
	tok := map[int]float64{}
	tim := map[int]time.Duration{}
	for _, j := range pilotStages {
		var ts []float64
		var ds []time.Duration
		for _, t := range trials {
			if c, ok := t[j]; ok {
				ts = append(ts, c.Tok)
				ds = append(ds, c.Time)
			}
		}
		if len(ts) == 0 {
			panic("cost: PilotCaps needs costs at each of stages 2..4 (G22)")
		}
		tok[j] = median(ts)
		tim[j] = time.Duration(median(durations(ds)))
	}
	var ts []float64
	var ds []time.Duration
	for _, t := range trials {
		if c, ok := t[1]; ok {
			ts = append(ts, c.Tok)
			ds = append(ds, c.Time)
		}
	}
	if len(ts) == 0 {
		panic("cost: PilotCaps needs costs at stage 1 (G34)")
	}
	return Caps{Tok: Fit(tok), Time: FitTime(tim), Stage1: Cost{Tok: median(ts), Time: time.Duration(median(durations(ds)))}}
}

func durations(ds []time.Duration) []float64 {
	out := make([]float64, len(ds))
	for i, d := range ds {
		out[i] = float64(d)
	}
	return out
}

func median(xs []float64) float64 {
	s := append([]float64{}, xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
