package dataset_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func TestRows_shouldCensorOnlyTheTruncatedStage(t *testing.T) {
	// setup
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 3, PerStage: map[int]cost.Cost{
		1: {Tok: 1, Time: time.Second}, 2: {Tok: 2, Time: 2 * time.Second}, 3: {Tok: 3, Time: 3 * time.Second}}}

	// execute
	rows := dataset.Rows("7", "b", "T", s)

	// assert
	if len(rows) != 6 {
		t.Fatalf("want 6 rows, got %d", len(rows))
	}
	for _, r := range rows {
		if r.Cens != (r.Stage == 3) || r.Group != 1 || r.Trial != "7-T" || r.Type != "b" {
			t.Errorf("unexpected row %+v", r)
		}
		want := float64(r.Stage)
		if r.Cost != want {
			t.Errorf("stage %d %s: want %v, got %v", r.Stage, r.Metric, want, r.Cost)
		}
	}
}

func TestRows_shouldNotCensorACompletedTrial(t *testing.T) {
	// setup
	s := trial.Summary{Outcome: trial.Completed, Stage: 2, PerStage: map[int]cost.Cost{1: {Tok: 1}, 2: {Tok: 2}}}

	// execute
	rows := dataset.Rows("1", "a", "C", s)

	// assert
	for _, r := range rows {
		if r.Cens || r.Group != 0 {
			t.Errorf("unexpected row %+v", r)
		}
	}
}

func TestReadDone(t *testing.T) {
	// execute
	got, err := dataset.ReadDone(strings.NewReader("1 a attempt1\n2 c attempt2\n"))

	// assert
	if err != nil || len(got) != 2 || got[1] != (dataset.Accepted{Pair: "2", Type: "c", Attempt: "attempt2"}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestFirstPairs_shouldTakeTheFirstAcceptedPairsByNumber(t *testing.T) {
	// setup: pair 3 went missing, so pair 6 was run in its place (G33)
	acc := []dataset.Accepted{{Pair: "6"}, {Pair: "1"}, {Pair: "10"}, {Pair: "2"}, {Pair: "4"}, {Pair: "5"}}

	// execute
	got, err := dataset.FirstPairs(acc, 5)

	// assert
	var pairs []string
	for _, a := range got {
		pairs = append(pairs, a.Pair)
	}
	if err != nil || strings.Join(pairs, " ") != "1 2 4 5 6" {
		t.Errorf("want pairs 1 2 4 5 6, got %v (%v)", pairs, err)
	}
}

func TestFirstPairs_shouldFailWithTooFewPairs(t *testing.T) {
	// execute
	_, err := dataset.FirstPairs([]dataset.Accepted{{Pair: "1"}}, 5)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestFirstPairs_shouldAcceptExactlyEnoughPairs(t *testing.T) {
	// execute
	got, err := dataset.FirstPairs([]dataset.Accepted{{Pair: "2"}, {Pair: "1"}}, 2)

	// assert
	if err != nil || len(got) != 2 || got[0].Pair != "1" {
		t.Errorf("want pairs 1 2, got %v (%v)", got, err)
	}
}

func TestRowsWith_shouldAddTheBreakdownTheSendBacksAndTheQualityOfAStage(t *testing.T) {
	// setup: stage 1 truncated, sent back twice
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 1, PerStage: map[int]cost.Cost{1: {Tok: 10, Time: time.Second}},
		SendBacks: map[int]int{1: 2}, Interventions: 3, UsageLimits: 1}
	x := dataset.Extra{
		Breakdown: map[int]dataset.Kinds{1: {Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}},
		StageEnd:  map[int]dataset.Quality{1: {Q: 0.25, QOld: 0.5}},
		Residual:  0.01,
	}

	// execute
	rows := dataset.RowsWith("7", "a", "C", s, x)

	// assert
	want := map[string]float64{"tok": 10, "time": 1, "tok_nocw": 6, "tok_nocr": 7, "tok_input": 1, "tok_output": 2, "tok_cache_read": 3, "tok_cache_write": 4}
	if len(rows) != len(want) {
		t.Fatalf("want %d rows, got %d", len(want), len(rows))
	}
	for _, r := range rows {
		if w, ok := want[r.Metric]; !ok || r.Cost != w {
			t.Errorf("%s: want %v, got %v", r.Metric, w, r.Cost)
		}
		if !r.Cens || r.SendBacks != 2 || r.Q != 0.25 || r.QOld != 0.5 || r.Residual != 0.01 || r.Reached != 1 || r.Completed || r.Interventions != 3 || r.UsageLimits != 1 {
			t.Errorf("unexpected row %+v", r)
		}
	}
}

func TestRows_shouldLeaveTheQualityMissingWithoutTheFiles(t *testing.T) {
	s := trial.Summary{Outcome: trial.Completed, Stage: 2, PerStage: map[int]cost.Cost{1: {Tok: 1}, 2: {Tok: 2}}, SendBacks: map[int]int{2: 5}}
	rows := dataset.Rows("1", "a", "T", s)
	if len(rows) != 4 {
		t.Fatalf("want only tok and time without a breakdown, got %d rows", len(rows))
	}
	for _, r := range rows {
		if !math.IsNaN(r.Q) || !math.IsNaN(r.QOld) || !math.IsNaN(r.Residual) || r.Reached != 2 || !r.Completed {
			t.Errorf("unexpected row %+v", r)
		}
		if want := map[int]int{1: 0, 2: 5}[r.Stage]; r.SendBacks != want {
			t.Errorf("stage %d: want %d send-backs, got %d", r.Stage, want, r.SendBacks)
		}
	}
}

func TestKindsOf_shouldPriceEveryModelsTokensByKind(t *testing.T) {
	p := cost.Prices{Input: 1, Output: 10, CacheRead: 100, CacheWrite5m: 1000, CacheWrite1h: 10000}
	got := dataset.KindsOf(map[string]cost.Tokens{
		"a": {Input: 1e6, Output: 1e6, CacheRead: 1e6, CacheWrite5m: 1e6, CacheWrite1h: 1e6},
		"b": {Input: 2e6}}, p)
	if got != (dataset.Kinds{Input: 3, Output: 10, CacheRead: 100, CacheWrite: 11000}) {
		t.Errorf("got %+v", got)
	}
}

func TestReadBreakdown_shouldSumTheTurnsOfEachStage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "turns.jsonl")
	body := `{"Stage":1,"Turn":{"Tokens":{"m":{"Input":1000000}}}}
{"Stage":1,"Turn":{"Tokens":{"m":{"Output":1000000}}}}
{"Stage":2,"Turn":{"Tokens":{"m":{"CacheRead":1000000,"CacheWrite1h":1000000}}}}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := dataset.ReadBreakdown(path, cost.Model{Prices: cost.Opus55})
	if err != nil {
		t.Fatal(err)
	}
	if got[1] != (dataset.Kinds{Input: 4, Output: 20}) || got[2] != (dataset.Kinds{CacheRead: 0.2, CacheWrite: 8}) {
		t.Errorf("got %+v", got)
	}
}

func TestReadStageEnd_shouldReadQAndQOldWithNA(t *testing.T) {
	dir := t.TempDir()
	tsv := "stage\tdecided\twrong\tq\tq_new\tq_old\tload_error\n1\t4\t1\t0.25\tNA\t0.5\t0\n2\t0\t0\tNA\tNA\tNA\t1\n"
	if err := os.WriteFile(filepath.Join(dir, "stage-end.tsv"), []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := dataset.ReadStageEnd(filepath.Join(dir, "stage-end.tsv"))
	if err != nil || got[1] != (dataset.Quality{Q: 0.25, QOld: 0.5}) || !math.IsNaN(got[2].Q) || !math.IsNaN(got[2].QOld) {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err := dataset.ReadStageEnd(filepath.Join(dir, "absent.tsv")); err != nil || len(got) != 0 {
		t.Errorf("want no rows for an absent file, got %+v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "residual.tsv"), []byte("stage\tq\tload_error\n43\t0.002\t0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r, err := dataset.ReadResidual(filepath.Join(dir, "residual.tsv")); err != nil || r != 0.002 {
		t.Errorf("want 0.002, got %v, %v", r, err)
	}
	if r, err := dataset.ReadResidual(filepath.Join(dir, "absent.tsv")); err != nil || !math.IsNaN(r) {
		t.Errorf("want NA, got %v, %v", r, err)
	}
}

func TestWriteTSV_shouldWriteTheNewColumnsWithNA(t *testing.T) {
	var b strings.Builder
	rows := []dataset.Row{{Pair: "1", Trial: "1-T", Group: 1, Type: "a", Stage: 2, Metric: "tok_input", Cost: 0.5, Cens: true,
		SendBacks: 3, Q: 0.1, QOld: math.NaN(), Residual: math.NaN(), Reached: 2, Completed: false, Interventions: 1, UsageLimits: 0}}
	if err := dataset.WriteTSV(&b, rows); err != nil {
		t.Fatal(err)
	}
	want := "pair\ttrial\tgroup\ttype\tstage\tmetric\tcost\tcens\tsendbacks\tq\tq_old\tresidual\treached\tcompleted\tinterventions\tusage_limits\n" +
		"1\t1-T\t1\ta\t2\ttok_input\t0.5\t1\t3\t0.10000000000000001\tNA\tNA\t2\t0\t1\t0\n"
	if b.String() != want {
		t.Errorf("want\n%q\ngot\n%q", want, b.String())
	}
}

func TestLoad_shouldJoinTheRecordFilesOfEveryAcceptedTrial(t *testing.T) {
	runs := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(runs, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runs, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("done.txt", "3 b attempt1\n")
	for _, g := range []string{"T", "C"} {
		write("pair3/attempt1/"+g+"/summary.json", `{"summary":{"Outcome":0,"Stage":1,"PerStage":{"1":{"Tok":4,"Time":1000000000}},"SendBacks":{"1":1}},"error":""}`)
		write("pair3/attempt1/"+g+"/turns.jsonl", `{"Stage":1,"Turn":{"Tokens":{"m":{"Input":1000000}}}}`+"\n")
	}
	write("pair3/attempt1/T/stage-end.tsv", "stage\tq\tq_old\n1\t0.5\t0.25\n")

	// execute
	rows, err := dataset.Load(runs)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 16 {
		t.Fatalf("want 8 metrics for 2 trials, got %d rows", len(rows))
	}
	for _, r := range rows {
		if r.Trial == "3-T" && (r.Q != 0.5 || r.QOld != 0.25) || r.Trial == "3-C" && !math.IsNaN(r.Q) {
			t.Errorf("unexpected quality %+v", r)
		}
		if r.Metric == "tok_input" && r.Cost != 4 || r.SendBacks != 1 {
			t.Errorf("unexpected row %+v", r)
		}
	}
	// turns.jsonl is required for the breakdown
	if err := os.Remove(filepath.Join(runs, "pair3/attempt1/C/turns.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := dataset.Load(runs); err == nil {
		t.Error("want an error without turns.jsonl")
	}
}

func TestWriteTSV_shouldWriteEveryRow(t *testing.T) {
	var b strings.Builder
	rows := []dataset.Row{{Pair: "1", Metric: "tok", Q: math.NaN(), QOld: math.NaN(), Residual: math.NaN(), Completed: true},
		{Pair: "2", Metric: "time", Q: math.NaN(), QOld: math.NaN(), Residual: math.NaN()}}
	if err := dataset.WriteTSV(&b, rows); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[2], "2\t") || strings.Split(lines[1], "\t")[13] != "1" {
		t.Errorf("want a header and both rows, completion as 1, got %q", lines)
	}
}

func TestReadStageEnd_shouldReadAShortRowAsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stage-end.tsv")
	if err := os.WriteFile(path, []byte("stage\tq\tq_old\n3\t0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := dataset.ReadStageEnd(path)
	if err != nil || got[3].Q != 0.5 || !math.IsNaN(got[3].QOld) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestLoad_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: one trial lacks turns.jsonl, the other summary.json; the error
	// must not show the record's path, whose last element is the group
	// (blinding, G42; independent audit).
	runs := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(runs, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runs, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("done.txt", "3 b attempt1\n")
	write("pair3/attempt1/T/summary.json", `{"summary":{"Outcome":0,"Stage":1}}`)
	write("pair3/attempt1/C/turns.jsonl", "")

	for _, missing := range []string{"T", "C"} {
		if missing == "C" {
			write("pair3/attempt1/T/turns.jsonl", "")
		}

		// execute
		_, err := dataset.Load(runs)

		// assert
		if err == nil || strings.Contains(err.Error(), "/T") || strings.Contains(err.Error(), "/C") || !strings.Contains(err.Error(), "pair 3 attempt1") {
			t.Errorf("want an error naming pair 3 attempt1 only, got %v", err)
		}
	}
}

func TestLoad_shouldTakeTheGroupsOfTheNewLayoutFromTheGroupsFile(t *testing.T) {
	// setup: records with random names (DR-109); the T trial passed stage 2
	runs := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(runs, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runs, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("done.txt", "3 b attempt1\n")
	write("pair3/attempt1/groups.tsv", "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n")
	for id, stage := range map[string]string{"f0e1d2c3b4a5": "2", "0a1b2c3d4e5f": "1"} {
		write("pair3/attempt1/"+id+"/summary.json", `{"summary":{"Outcome":0,"Stage":`+stage+`,"PerStage":{"1":{"Tok":4,"Time":1000000000}}},"error":""}`)
		write("pair3/attempt1/"+id+"/turns.jsonl", "")
	}

	// execute
	rows, err := dataset.Load(runs)

	// assert
	if err != nil || len(rows) != 16 {
		t.Fatalf("want 16 rows, got %d, %v", len(rows), err)
	}
	for _, r := range rows {
		if r.Trial == "3-T" && (r.Group != 1 || r.Reached != 2) || r.Trial == "3-C" && (r.Group != 0 || r.Reached != 1) {
			t.Errorf("unexpected row %+v", r)
		}
	}
}

// writeRuns returns a function that writes a file under a new runs directory.
func writeRuns(t *testing.T) (string, func(p, s string)) {
	t.Helper()
	runs := t.TempDir()
	return runs, func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(runs, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runs, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	overloadedTurn = `{"Stage":2,"Turn":{"SessionID":"s","Error":"api_error: overloaded"}}` + "\n"
	unknownTurn    = `{"Stage":2,"Turn":{"SessionID":"s"}}` + "\n"
	completedTurn  = `{"Stage":2,"Turn":{"SessionID":"s","Completed":true}}` + "\n"
	completed      = `{"summary":{"Outcome":0},"error":""}`
	truncated      = `{"summary":{"Outcome":1},"error":""}`
)

func TestResends_shouldCountTheTurnsThatEndedWithAnErrorPerKindAndGroup(t *testing.T) {
	// setup: every attempt counts, accepted or redone (DR-114, G76); a trial
	// truncated while a turn was being sent again counts as truncated under
	// the kind of its last turn
	runs, write := writeRuns(t)
	write("pair1/attempt1/T/turns.jsonl", overloadedTurn+completedTurn)
	write("pair1/attempt1/T/summary.json", completed)
	write("pair1/attempt1/C/turns.jsonl", unknownTurn+unknownTurn)
	write("pair1/attempt1/C/summary.json", truncated)
	write("pair1/attempt2/T/turns.jsonl", overloadedTurn+overloadedTurn+completedTurn)
	write("pair1/attempt2/T/summary.json", `{"summary":{"Outcome":0},"error":"scorer: worker died"}`)
	write("pair2/attempt1/C/turns.jsonl", overloadedTurn+completedTurn)
	write("pair2/attempt1/C/summary.json", truncated)
	write("pair2/attempt1/T/summary.json", completed) // no turns: the harness stopped early

	// execute
	byGroup, err := dataset.Resends(runs, false)
	pooled, err2 := dataset.Resends(runs, true)

	// assert
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	want := []dataset.ResendCount{
		{Kind: "api_error: overloaded", Group: "C", Turns: 1},
		{Kind: "api_error: overloaded", Group: "T", Turns: 3},
		{Kind: "unknown", Group: "C", Turns: 2, Truncated: 1},
	}
	if !slices.Equal(byGroup, want) {
		t.Errorf("want %+v, got %+v", want, byGroup)
	}
	wantPooled := []dataset.ResendCount{{Kind: "api_error: overloaded", Group: "both", Turns: 4}, {Kind: "unknown", Group: "both", Turns: 2, Truncated: 1}}
	if !slices.Equal(pooled, wantPooled) {
		t.Errorf("want %+v, got %+v", wantPooled, pooled)
	}
}

func TestResends_shouldReadTheGroupsOfTheNewLayout(t *testing.T) {
	// setup: an attempt of each layout, and one stopped before any turn
	runs, write := writeRuns(t)
	write("pair1/attempt1/T/turns.jsonl", overloadedTurn)
	write("pair1/attempt1/T/summary.json", truncated)
	write("pair1/attempt1/C/turns.jsonl", completedTurn)
	write("pair2/attempt1/groups.tsv", "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n")
	write("pair2/attempt1/0a1b2c3d4e5f/turns.jsonl", overloadedTurn)
	write("pair2/attempt1/f0e1d2c3b4a5/turns.jsonl", overloadedTurn+completedTurn)
	write("pair3/attempt1/groups.tsv", "0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n")

	// execute
	got, err := dataset.Resends(runs, false)

	// assert
	want := []dataset.ResendCount{{Kind: "api_error: overloaded", Group: "C", Turns: 1}, {Kind: "api_error: overloaded", Group: "T", Turns: 2, Truncated: 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("want %+v, got %+v, %v", want, got, err)
	}
}

func TestResends_shouldNameOnlyThePairAndAttemptOfAMalformedRecord(t *testing.T) {
	// setup
	runs, write := writeRuns(t)
	write("pair4/attempt2/T/turns.jsonl", "{\n")

	// execute
	_, err := dataset.Resends(runs, false)

	// assert
	if err == nil || strings.Contains(err.Error(), "/T") || !strings.Contains(err.Error(), "pair 4 attempt2") {
		t.Errorf("want an error naming pair 4 attempt2 only, got %v", err)
	}
}

func TestWriteResends_shouldWriteATSVWithOneLinePerKind(t *testing.T) {
	var b strings.Builder
	err := dataset.WriteResends(&b, []dataset.ResendCount{{Kind: "api_error: a\nb", Group: "T", Turns: 2, Truncated: 1}, {Kind: "unknown", Group: "C", Turns: 1}})
	if err != nil || b.String() != "kind\tgroup\tturns\ttruncated\napi_error: a\\nb\tT\t2\t1\nunknown\tC\t1\t0\n" {
		t.Errorf("got %q, %v", b.String(), err)
	}
}

func TestRows_shouldCensorAStageTruncatedWhileResendingAtItsRecordedCost(t *testing.T) {
	// setup: stage 2 was truncated when its time cost of a minute and the
	// lost time of the turns that ended with an error reached the time cap;
	// the lost time is not a cost (DR-114, addendum)
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 2, TruncatedAtError: true, ErrorTime: 8 * time.Hour,
		PerStage: map[int]cost.Cost{1: {Tok: 1, Time: time.Second}, 2: {Tok: 2, Time: time.Minute}}}

	// execute
	rows := dataset.Rows("7", "a", "T", s)

	// assert: the stage's cost is the recorded value, a lower bound
	for _, r := range rows {
		if r.Stage == 2 && r.Metric == "time" && (!r.Cens || r.Cost != 60) {
			t.Errorf("want stage 2 censored at 60 seconds, got %+v", r)
		}
		if r.Stage == 1 && r.Cens {
			t.Errorf("want stage 1 not censored, got %+v", r)
		}
	}
}

func TestRowsWith_shouldAddTheStageTruncatedBeforeItsTurnAtCostZero(t *testing.T) {
	// setup: the trials ended after the turn of stage 1 passed it, so the
	// trial was truncated at stage 2 without its turn (DR-120, G139); the
	// summary has no cost of stage 2
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 2, PerStage: map[int]cost.Cost{1: {Tok: 5, Time: time.Second}},
		SendBacks: map[int]int{}}
	x := dataset.Extra{Breakdown: map[int]dataset.Kinds{1: {Input: 5}}, Residual: math.NaN()}

	// execute
	rows := dataset.RowsWith("1", "a", "T", s, x)

	// assert: every metric of stage 2 has a row at cost 0, censored, after
	// those of stage 1
	n := 0
	for i, r := range rows {
		if r.Stage != 2 {
			if r.Cens {
				t.Errorf("want stage %d not censored, got %+v", r.Stage, r)
			}
			continue
		}
		n++
		if !r.Cens || r.Cost != 0 || r.Reached != 2 || r.Completed || r.SendBacks != 0 || !math.IsNaN(r.Q) || i < 8 {
			t.Errorf("want stage 2 censored at cost 0 after stage 1, got row %d %+v", i, r)
		}
	}
	if n != 8 {
		t.Errorf("want 8 rows of stage 2, got %d", n)
	}
}

func TestRows_shouldAddTheStageTruncatedBeforeTheFirstTurn(t *testing.T) {
	// setup: the trials ended before the trial sent its first turn
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 1, PerStage: map[int]cost.Cost{}}

	// execute
	rows := dataset.Rows("1", "a", "C", s)

	// assert
	if len(rows) != 2 || rows[0].Metric != "tok" || rows[1].Metric != "time" {
		t.Fatalf("want the tok and time rows of stage 1, got %+v", rows)
	}
	for _, r := range rows {
		if r.Stage != 1 || !r.Cens || r.Cost != 0 {
			t.Errorf("want stage 1 censored at cost 0, got %+v", r)
		}
	}
}

func TestRows_shouldAddNoStageToACompletedTrial(t *testing.T) {
	// setup: a completed trial's Stage is its last stage, which it has
	s := trial.Summary{Outcome: trial.Completed, Stage: 3, PerStage: map[int]cost.Cost{1: {Tok: 1}, 2: {Tok: 2}}}

	// execute
	rows := dataset.Rows("1", "a", "C", s)

	// assert
	for _, r := range rows {
		if r.Stage == 3 {
			t.Errorf("want no row of stage 3, got %+v", r)
		}
	}
}

func TestReadBreakdown_shouldPriceATieredModelsTurnCallByCall(t *testing.T) {
	// setup: a call over 5 prompt tokens pays 10 times the price; the turn's
	// calls of 5 and 6 input tokens (G153)
	path := filepath.Join(t.TempDir(), "turns.jsonl")
	body := `{"Stage":1,"Turn":{"Tokens":{"m":{"Input":11}},"Calls":[{"Input":5},{"Input":6,"Output":1}]}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	m := cost.Model{Prices: cost.Prices{Input: 1, Output: 2}, Long: cost.Prices{Input: 10, Output: 20}, LongOver: 5}

	// execute
	got, err := dataset.ReadBreakdown(path, m)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if want := (dataset.Kinds{Input: (5 + 60) / 1e6, Output: 20 / 1e6}); math.Abs(got[1].Input-want.Input) > 1e-15 || math.Abs(got[1].Output-want.Output) > 1e-15 {
		t.Errorf("want %+v, got %+v", want, got[1])
	}
}
