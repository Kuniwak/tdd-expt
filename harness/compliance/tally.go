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

// ByKind tallies the request events and the counterexample events apart
// (formal-plan.md 2.6). js[i] is the judgment of events[i].
func ByKind(events []Event, js []Judgment) (request, counterexample Tally) {
	for i, e := range events {
		if len(e.CEs) > 0 {
			counterexample.add(js[i])
		} else {
			request.add(js[i])
		}
	}
	return request, counterexample
}

// Red counts the test-first events whose window shows a failing test in the
// replay of the tests (formal-plan.md 2.6, DR-090). Observed counts the
// windows with at least one snapshot whose replay ran tests and gave the
// same results twice; Red those of them where a test failed.
type Red struct {
	TestFirst, Observed, Red int
}

// Share returns Red over Observed; ok is false without an observed window.
func (r Red) Share() (float64, bool) {
	if r.Observed == 0 {
		return 0, false
	}
	return float64(r.Red) / float64(r.Observed), true
}

// RedInWindows counts the windows (the commits of the window of each
// test-first event) with a failure. red tells, for a commit, whether its
// replay observed tests and whether one of them failed.
func RedInWindows(windows [][]string, red func(commit string) (observed, failed bool)) Red {
	out := Red{TestFirst: len(windows)}
	for _, w := range windows {
		seen, failed := false, false
		for _, c := range w {
			o, f := red(c)
			seen = seen || o
			failed = failed || o && f
		}
		if seen {
			out.Observed++
		}
		if failed {
			out.Red++
		}
	}
	return out
}
