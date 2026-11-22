package hostmon

import (
	"cmp"
	"slices"
)

// Key names an attempt of a pair: runs/pair<Pair>/attempt<Attempt>.
type Key struct{ Pair, Attempt int }

// Attempt is the interval of an attempt.
type Attempt struct {
	Key
	Interval
	// Logged is false for an attempt without a line in pairs.log (pairs.sh
	// stopped during it). It then ends at the next attempt's start, or at
	// the end of the record.
	Logged bool
}

// Attempts makes the interval of each attempt from the creation time of its
// directory (pairs.sh makes it just before both trials start) to its line in
// pairs.log (written after the faults are classified and the health check
// runs). recordEnd is the time of the last row of mem.tsv. A log line without
// a directory is left out. The result is in the order of the starts.
func Attempts(starts map[Key]int64, logged []Logged, recordEnd int64) []Attempt {
	ends := map[Key]int64{}
	for _, l := range logged {
		ends[Key{Pair: l.Pair, Attempt: l.Attempt}] = l.End
	}
	out := make([]Attempt, 0, len(starts))
	for k, s := range starts {
		out = append(out, Attempt{Key: k, Interval: Interval{Start: s}})
	}
	slices.SortFunc(out, func(a, b Attempt) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Pair, b.Pair), cmp.Compare(a.Attempt, b.Attempt))
	})
	for i := range out {
		if e, ok := ends[out[i].Key]; ok {
			out[i].End, out[i].Logged = e, true
		} else if i+1 < len(out) {
			out[i].End = out[i+1].Start
		} else {
			out[i].End = max(out[i].Start, recordEnd)
		}
	}
	return out
}
