package pilotb_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/pilotb"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func summary(truncatedAt int, tok map[int]float64) trial.Summary {
	s := trial.Summary{Outcome: trial.Completed, Stage: 20, PerStage: map[int]cost.Cost{}}
	if truncatedAt > 0 {
		s.Outcome, s.Stage = trial.TruncatedAt, truncatedAt
	}
	for k, v := range tok {
		s.PerStage[k] = cost.Cost{Tok: v, Time: time.Duration(v) * time.Minute}
	}
	return s
}

func TestFromSummary_shouldSumStages12To20AndLeaveOutStage11(t *testing.T) {
	// execute
	got := pilotb.FromSummary(summary(0, map[int]float64{11: 100, 12: 1, 13: 2, 20: 3}))

	// assert
	if got.Tok != 6 || got.Time != 6 || got.Tok11 != 106 || got.Missing || got.Truncated {
		t.Errorf("want 6, 6 and 106 with stage 11, got %+v", got)
	}
}

func TestFromSummary_shouldKeepATrialTruncatedAtStage11AsTruncated(t *testing.T) {
	// DR-108, addendum 1: a trial truncated at stage 11 is not missing; it
	// ranks highest.
	got := pilotb.FromSummary(summary(11, map[int]float64{11: 50}))
	if got.Missing || !got.Truncated || got.TruncatedStage != 11 || got.Tok != 0 || got.Tok11 != 50 {
		t.Errorf("want truncated at 11, not missing, got %+v", got)
	}
	got = pilotb.FromSummary(summary(15, map[int]float64{11: 1, 12: 2, 15: 4}))
	if got.Missing || !got.Truncated || got.TruncatedStage != 15 || got.Tok != 6 {
		t.Errorf("want truncated at 15 with the lower bound 6, got %+v", got)
	}
}

func TestCostlier_shouldTieTrialsTruncatedAtStage11AndPutThemOnTop(t *testing.T) {
	at11 := pilotb.Trial{Tok11: 50, Truncated: true, TruncatedStage: 11}
	at11More := pilotb.Trial{Tok11: 90, Time11: 90, Truncated: true, TruncatedStage: 11}
	early := pilotb.Trial{Tok: 5, Truncated: true, TruncatedStage: 12}
	done := pilotb.Trial{Tok: 1000, Time: 1000}
	for _, m := range []pilotb.Metric{pilotb.Tokens, pilotb.Minutes} {
		if pilotb.Costlier(at11, at11More, m) || pilotb.Costlier(at11More, at11, m) {
			t.Error("want two trials truncated at stage 11 tied")
		}
		if !pilotb.Costlier(at11, early, m) || pilotb.Costlier(early, at11, m) || !pilotb.Costlier(at11, done, m) {
			t.Error("want a trial truncated at stage 11 above the others")
		}
	}
}

func TestCompare_shouldTakeStage11TruncationsAsInfiniteInTheMedians(t *testing.T) {
	at11 := pilotb.Trial{Tok11: 50, Truncated: true, TruncatedStage: 11}
	// setup: X's median is a stage-11 truncation, so it is infinite; the
	// ranges are apart and the ratio is at or above any cap.
	x := append(trials(20, 21), at11, at11, at11)

	// execute
	got := pilotb.Compare(trials(10, 11, 12, 13, 14), x, pilotb.Tokens)

	// assert
	if !math.IsInf(got.Medians[1], 1) || !math.IsInf(got.Ratio, 1) || !got.Apart || !got.Differs || got.Missing[1] != 0 || got.N[1] != 5 {
		t.Errorf("want an infinite median and ratio, apart, got %+v", got)
	}
	// the median stays finite while fewer than half are stage-11 truncations
	got = pilotb.Compare(trials(10, 11, 12, 13, 14), append(trials(20, 21, 22), at11), pilotb.Tokens)
	if got.Medians[1] != 21.5 {
		t.Errorf("want the median 21.5, got %+v", got.Medians)
	}
	// both medians infinite: no ratio, and tied ranks overlap
	got = pilotb.Compare([]pilotb.Trial{at11, at11, at11}, []pilotb.Trial{at11, at11}, pilotb.Tokens)
	if !math.IsNaN(got.Ratio) || got.Apart || got.Differs {
		t.Errorf("want no ratio and overlapping ranges, got %+v", got)
	}
}

func TestCostlier_shouldPutTruncatedTrialsAboveTheOthers(t *testing.T) {
	done := pilotb.Trial{Tok: 100}
	early := pilotb.Trial{Tok: 5, Truncated: true, TruncatedStage: 13}
	late := pilotb.Trial{Tok: 50, Truncated: true, TruncatedStage: 18}
	lateMore := pilotb.Trial{Tok: 60, Truncated: true, TruncatedStage: 18}
	cases := []struct {
		a, b pilotb.Trial
		want bool
	}{
		{early, done, true}, {done, early, false}, {early, late, true}, {late, early, false},
		{lateMore, late, true}, {done, pilotb.Trial{Tok: 99}, true}, {pilotb.Trial{Tok: 99}, done, false}, {done, done, false},
	}
	for i, c := range cases {
		if got := pilotb.Costlier(c.a, c.b, pilotb.Tokens); got != c.want {
			t.Errorf("case %d: want %v, got %v", i, c.want, got)
		}
	}
}

func trials(vals ...float64) []pilotb.Trial {
	var out []pilotb.Trial
	for _, v := range vals {
		out = append(out, pilotb.Trial{Tok: v, Time: v})
	}
	return out
}

func TestCompare_shouldNeedARatioOf12AndRangesApart(t *testing.T) {
	cases := []struct {
		a, b []pilotb.Trial
		diff bool
	}{
		{trials(10, 11, 12, 13, 14), trials(20, 21, 22, 23, 24), true},            // ratio 22/12, apart
		{trials(10, 11, 12, 13, 22), trials(20, 21, 22, 23, 24), false},           // a tie at 22 overlaps
		{trials(10, 11, 12, 13, 14), trials(14.1, 14.2, 14.3, 14.4, 14.5), false}, // apart but ratio 14.3/12 below 1.2
		{trials(20, 21, 22, 23, 24), trials(10, 11, 12, 13, 14), true},            // either direction
	}
	for i, c := range cases {
		// execute
		got := pilotb.Compare(c.a, c.b, pilotb.Tokens)

		// assert
		if got.Differs != c.diff {
			t.Errorf("case %d: want %v, got %+v", i, c.diff, got)
		}
	}
	got := pilotb.Compare(trials(10, 11, 12, 13, 14), trials(20, 21, 22, 23, 24), pilotb.Tokens)
	if math.Abs(got.Ratio-22.0/12) > 1e-12 || got.Apart != true || got.N[0] != 5 || got.N[1] != 5 {
		t.Errorf("want ratio 22/12 apart with 5 and 5, got %+v", got)
	}
}

func TestCompare_shouldLeaveOutMissingTrialsAndRankTruncatedOnesHighest(t *testing.T) {
	// setup: X has a truncated trial with a low lower bound; it still ranks
	// above every R trial, so the ranges are apart.
	r := trials(10, 11, 12, 13, 14)
	x := append(trials(20, 21, 22, 23), pilotb.Trial{Tok: 1, Truncated: true, TruncatedStage: 13})
	a := append(trials(20, 21, 22, 23, 24), pilotb.Trial{Missing: true})

	// execute
	gx, ga := pilotb.Compare(r, x, pilotb.Tokens), pilotb.Compare(r, a, pilotb.Tokens)

	// assert
	if !gx.Apart || math.Abs(gx.Ratio-21.0/12) > 1e-12 {
		t.Errorf("want apart with the median 21 (the lower bound kept), got %+v", gx)
	}
	if ga.N[1] != 5 || ga.Missing[1] != 1 {
		t.Errorf("want the missing trial left out and counted, got %+v", ga)
	}
}

func TestDecide_shouldSignalWhenEitherPairDiffers(t *testing.T) {
	by := map[string][]pilotb.Trial{"R": trials(10, 11, 12, 13, 14), "X": trials(10, 11, 12, 13, 14), "A": trials(20, 21, 22, 23, 24)}
	if d := pilotb.Decide(by); !d.Differs || d.RX.Differs || !d.RA.Differs {
		t.Errorf("want R-A to differ, got %+v", d)
	}
	by["A"] = trials(10, 11, 12, 13, 14)
	if d := pilotb.Decide(by); d.Differs {
		t.Errorf("want no difference, got %+v", d)
	}
}

func TestReadRuns_shouldReadAcceptedAndMissingTrials(t *testing.T) {
	// setup: rep 1 of R accepted at attempt 2, rep 1 of X missing
	dir := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("done.txt", "1 R attempt2\n")
	write("missing.txt", "1 X\n")
	write("rep1/R/attempt2/summary.json", `{"summary":{"Outcome":0,"Stage":20,"PerStage":{"11":{"Tok":9,"Time":60000000000},"12":{"Tok":2,"Time":120000000000}}},"error":""}`)

	// execute
	by, err := pilotb.ReadRuns(dir)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(by["R"]) != 1 || by["R"][0].Tok != 2 || by["R"][0].Time != 2 || by["R"][0].Tok11 != 11 {
		t.Errorf("want R's trial with 2 tokens and 2 minutes, got %+v", by["R"])
	}
	if len(by["X"]) != 1 || !by["X"][0].Missing {
		t.Errorf("want X's missing trial, got %+v", by["X"])
	}
}

func TestCompare_shouldHandleTheBoundaries(t *testing.T) {
	// a ratio of exactly 1.2 counts as a difference
	if got := pilotb.Compare(trials(9, 10, 11), trials(11.5, 12, 12.5), pilotb.Tokens); got.Ratio != 1.2 || !got.Differs {
		t.Errorf("ratio 1.2: want a difference, got %+v", got)
	}
	// an even number of trials takes the mean of the middle two
	if got := pilotb.Compare(trials(1, 2, 4, 5), trials(10, 20, 40, 50), pilotb.Tokens); got.Medians != [2]float64{3, 30} {
		t.Errorf("want medians 3 and 30, got %+v", got.Medians)
	}
	// a style without trials is never apart and has no median
	got := pilotb.Compare(nil, trials(10, 11), pilotb.Tokens)
	if got.Apart || got.Differs || !math.IsNaN(got.Medians[0]) || !math.IsNaN(got.Ratio) {
		t.Errorf("want nothing apart without trials, got %+v", got)
	}
	got = pilotb.Compare(trials(10, 11), []pilotb.Trial{{Missing: true}}, pilotb.Tokens)
	if got.Apart || got.N[1] != 0 {
		t.Errorf("want nothing apart when one side is all missing, got %+v", got)
	}
	// a median of 0 leaves the ratio undefined
	if got := pilotb.Compare(trials(0, 0, 0), trials(5, 6, 7), pilotb.Tokens); !math.IsNaN(got.Ratio) || got.Differs {
		t.Errorf("want no ratio with a zero median, got %+v", got)
	}
}

func TestReadRuns_shouldSkipBlankLinesAndReadEveryLine(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "missing.txt"), []byte("1 X\n\n2 X\n3 A\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	by, err := pilotb.ReadRuns(dir)

	// assert
	if err != nil || len(by["X"]) != 2 || len(by["A"]) != 1 {
		t.Errorf("want two X and one A, got %v, %v", by, err)
	}
}

func TestReadRuns_shouldCountFrom13WhenTheTrialsMergedStages(t *testing.T) {
	// setup: one merged trial (start.json says so) and one that is not
	dir := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("done.txt", "1 R attempt1\n1 X attempt1\n")
	write("rep1/R/attempt1/summary.json", `{"summary":{"Outcome":0,"Stage":19,"PerStage":{"11":{"Tok":5},"13":{"Tok":2}}}}`)
	write("rep1/R/attempt1/start.json", `{"first_stage":11,"merged":true}`)
	write("rep1/X/attempt1/summary.json", `{"summary":{"Outcome":0,"Stage":20,"PerStage":{"11":{"Tok":5},"12":{"Tok":3}}}}`)
	write("rep1/X/attempt1/start.json", `{"first_stage":11}`)

	// execute
	by, err := pilotb.ReadRuns(dir)

	// assert
	if err != nil || len(by["R"]) != 1 || by["R"][0].Tok != 2 || !by["R"][0].Merged || by["X"][0].Tok != 3 || by["X"][0].Merged {
		t.Errorf("got %+v (%v)", by, err)
	}
}
