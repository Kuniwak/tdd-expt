package compliance

import "sort"

// Tally counts the events of each kind: the four classes of formal-plan.md
// 1.12 with "not test-first" split into test-last and no test (DR-106,
// metric 4).
type Tally struct {
	TestFirst, Deemed, TestLast, NoTest, NoImplementation int
}

// Judged is the number of events with an implementation point, the
// denominator of rho (assumption G16).
func (t Tally) Judged() int { return t.TestFirst + t.Deemed + t.TestLast + t.NoTest }

// Rates returns rho+ and rho- over the tallied events; ok is false when no
// event has an implementation point. Unlike Rates, which sets rho to 0 for
// the trial's decision, a part of a trial without judged events has no rate.
func (t Tally) Rates() (plus, minus float64, ok bool) {
	n := t.Judged()
	if n == 0 {
		return 0, 0, false
	}
	return float64(t.TestFirst+t.Deemed) / float64(n), float64(t.TestFirst) / float64(n), true
}

func (t *Tally) add(j Judgment) {
	switch {
	case j.Class == TestFirst:
		t.TestFirst++
	case j.Class == DeemedTestFirst:
		t.Deemed++
	case j.Class == NotTestFirst && j.TestLast:
		t.TestLast++
	case j.Class == NotTestFirst:
		t.NoTest++
	default:
		t.NoImplementation++
	}
}

// TallyOf counts the judgments.
func TallyOf(js []Judgment) Tally {
	var t Tally
	for _, j := range js {
		t.add(j)
	}
	return t
}

// StageTally is the tally of the events of one stage.
type StageTally struct {
	Stage int
	Tally
}

// ByStage tallies the events of each stage, in stage order (DR-106,
// metric 5). js[i] is the judgment of events[i].
func ByStage(events []Event, js []Judgment) []StageTally {
	at := map[int]*Tally{}
	var stages []int
	for i, e := range events {
		if at[e.Stage] == nil {
			at[e.Stage] = &Tally{}
			stages = append(stages, e.Stage)
		}
		at[e.Stage].add(js[i])
	}
	sort.Ints(stages)
	out := make([]StageTally, len(stages))
	for i, k := range stages {
		out[i] = StageTally{Stage: k, Tally: *at[k]}
	}
	return out
}

// AroundCompaction tallies the events before and after the first automatic
// compaction, which happened in turn first (DR-106, metric 5). The event of
// that turn counts as before: its message was read before the compaction.
func AroundCompaction(events []Event, js []Judgment, first int) (before, after Tally) {
	for i, e := range events {
		if e.Turn <= first {
			before.add(js[i])
		} else {
			after.add(js[i])
		}
	}
	return before, after
}
