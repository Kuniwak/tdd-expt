package missing_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/missing"
)

// record writes a trial record that passed the given stages.
func record(t *testing.T, dir string, stages []int, files map[string]string) string {
	t.Helper()
	for _, k := range stages {
		d := filepath.Join(dir, "scoring", strconv.Itoa(k)+"-1")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "score.json"), []byte(`{"result":{"Counterexample":null}}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const stageEndHeader = "stage\tdecided\twrong\tq\tnew_decided\tnew_wrong\tq_new\told_decided\told_wrong\tq_old\tinvalid_decided\tinvalid_wrong\tq_invalid\ttimed_out\tuncallable\tload_error\trestored\n"

func TestCount_shouldTellMeasuredFromMissingStageEnds(t *testing.T) {
	// setup: stages 1..4 passed; stage 1 measured, 2 measured after the
	// dependencies were restored, 3 unloadable, 4 without a row.
	rec := record(t, t.TempDir(), []int{1, 2, 3, 4}, map[string]string{
		"stage-end.tsv": stageEndHeader +
			"1\t10\t0\t0\t1\t0\t0\t9\t0\t0\t0\t0\tNA\t0\t0\t0\t0\n" +
			"2\t10\t1\t0.1\t1\t0\t0\t9\t1\t0.11\t0\t0\tNA\t0\t0\t0\t1\n" +
			"3\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t1\t0\n",
		"overfit.tsv": "stage\tsent\tcandidates\texact\tnormalized\n1\t0\t0\t0\t0\n2\t1\t1\t0\t0\n",
		"subject-tests.jsonl": `{"stage":1,"status":"none","test_files":0}
{"stage":2,"status":"unrunnable","test_files":1}
{"stage":3,"status":"coverage-only","coverage_observed":true}
{"stage":4,"status":"measured","coverage_observed":false,"expect_judged":0}
`,
	})

	// execute
	got, err := missing.Count(rec)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := missing.Counts{
		Records:  1,
		StageEnd: missing.StageEndCounts{StageEnds: 4, Measured: 2, Restored: 1, LoadError: 1, NoRow: 1},
		Overfit:  missing.OverfitCounts{StageEnds: 4, Measured: 2, NoRow: 2},
		Subject: missing.SubjectCounts{StageEnds: 4, NoTests: 1, Unrunnable: 1, CoverageOnly: 1, Measured: 1,
			CoverageUnobserved: 1, ExpectationUndefined: 1},
	}
	if got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
}

func TestCount_shouldCountTheResidualOnlyForATrialThatPassedStage43(t *testing.T) {
	stages := make([]int, 43)
	for i := range stages {
		stages[i] = i + 1
	}
	// a trial that passed stage 43 without residual.tsv
	got, err := missing.Count(record(t, t.TempDir(), stages, nil))
	if err != nil || got.Residual != (missing.ResidualCounts{Eligible: 1, NoRow: 1}) || got.StageEnd.NoRow != 43 || got.Subject.NoRow != 43 {
		t.Errorf("want the residual and every stage end missing, got %+v, %v", got, err)
	}
	// measured, and unloadable
	got, _ = missing.Count(record(t, t.TempDir(), stages, map[string]string{"residual.tsv": stageEndHeader + "43\t2000\t3\t0.0015\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t0\t0\n"}))
	if got.Residual != (missing.ResidualCounts{Eligible: 1, Measured: 1}) {
		t.Errorf("want the residual measured, got %+v", got.Residual)
	}
	got, _ = missing.Count(record(t, t.TempDir(), stages, map[string]string{"residual.tsv": stageEndHeader + "43\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t1\t0\n"}))
	if got.Residual != (missing.ResidualCounts{Eligible: 1, LoadError: 1}) {
		t.Errorf("want the residual unloadable, got %+v", got.Residual)
	}
	// a trial that stopped before 43 has no residual to measure
	got, _ = missing.Count(record(t, t.TempDir(), []int{1, 2}, nil))
	if got.Residual != (missing.ResidualCounts{}) {
		t.Errorf("want no residual, got %+v", got.Residual)
	}
}

func TestCount_shouldUseTheLastLineOfAStageAndIgnoreRowsOfStagesNotPassed(t *testing.T) {
	rec := record(t, t.TempDir(), []int{1}, map[string]string{
		"subject-tests.jsonl": `{"stage":1,"status":"unrunnable"}
{"stage":1,"status":"measured","coverage_observed":true,"expect_judged":3}
{"stage":7,"status":"measured","coverage_observed":true,"expect_judged":3}
`,
		"overfit.tsv": "stage\tsent\tcandidates\texact\tnormalized\n7\t0\t0\t0\t0\n",
	})
	got, err := missing.Count(rec)
	if err != nil || got.Subject != (missing.SubjectCounts{StageEnds: 1, Measured: 1}) || got.Overfit != (missing.OverfitCounts{StageEnds: 1, NoRow: 1}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestCounts_AddAndFormat(t *testing.T) {
	a := missing.Counts{StageEnd: missing.StageEndCounts{StageEnds: 2, Measured: 1, LoadError: 1}, Records: 1}
	b := missing.Counts{StageEnd: missing.StageEndCounts{StageEnds: 3, Measured: 3}, Subject: missing.SubjectCounts{NoRow: 2}, Records: 1}
	sum := a.Add(b)
	if sum.StageEnd.StageEnds != 5 || sum.StageEnd.Measured != 4 || sum.StageEnd.LoadError != 1 || sum.Subject.NoRow != 2 || sum.Records != 2 {
		t.Errorf("got %+v", sum)
	}
	out := sum.Format()
	for _, line := range []string{"measure\titem\tcount\n", "records\ttrials\t2\n", "stage_end\tstage_ends\t5\n", "stage_end\tload_error\t1\n", "subject_tests\tno_row\t2\n", "residual\teligible\t0\n", "overfit\tno_row\t0\n"} {
		if !strings.Contains(out, line) {
			t.Errorf("want %q in\n%s", line, out)
		}
	}
	if strings.Contains(out, "T") && strings.Contains(out, "\tT\t") {
		t.Error("no group label")
	}
}

func TestCount_shouldFailOnARecordWithoutScorings(t *testing.T) {
	if _, err := missing.Count(t.TempDir()); err == nil {
		t.Error("want an error")
	}
}

func TestRuns_shouldPoolBothTrialsOfEveryAcceptedPair(t *testing.T) {
	runs := t.TempDir()
	for _, g := range []string{"T", "C"} {
		dir := filepath.Join(runs, "pair2", "attempt3", g)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		record(t, dir, []int{1, 2}, nil)
	}
	if err := os.WriteFile(filepath.Join(runs, "done.txt"), []byte("2 a attempt3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := missing.Runs(runs)

	// assert
	if err != nil || got.Records != 2 || got.StageEnd.StageEnds != 4 || got.StageEnd.NoRow != 4 {
		t.Errorf("got %+v, %v", got, err)
	}
	// an error names the record by pair and attempt only
	if err := os.WriteFile(filepath.Join(runs, "pair2", "attempt3", "C", "overfit.tsv"), []byte("stage\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = missing.Runs(runs)
	if err == nil || !strings.HasPrefix(err.Error(), "pair 2 attempt3: ") || strings.Contains(err.Error(), "/C") {
		t.Errorf("want a blinded error, got %v", err)
	}
}

func TestCount_shouldCountOnlyTheRestoredMeasurementsAsRestored(t *testing.T) {
	rec := record(t, t.TempDir(), []int{1, 2, 3}, map[string]string{
		"stage-end.tsv": "stage\tq\tload_error\trestored\n1\t0\t0\t0\n2\t0\t0\t1\n3\t0\t0\t0\n",
	})
	got, err := missing.Count(rec)
	if err != nil || got.StageEnd != (missing.StageEndCounts{StageEnds: 3, Measured: 3, Restored: 1}) {
		t.Errorf("got %+v, %v", got.StageEnd, err)
	}
}

func TestCount_shouldHandleARecordWithoutPassedStagesAndShortRows(t *testing.T) {
	// a record whose scorings all failed: no stage end, no residual
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "scoring"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := missing.Count(dir); err != nil || got != (missing.Counts{Records: 1}) {
		t.Errorf("want nothing counted, got %+v, %v", got, err)
	}
	// a row shorter than the header reads its missing fields as empty
	rec := record(t, t.TempDir(), []int{1}, map[string]string{"stage-end.tsv": "stage\tq\tload_error\n1\t0\n"})
	if got, err := missing.Count(rec); err != nil || got.StageEnd.Measured != 1 {
		t.Errorf("got %+v, %v", got.StageEnd, err)
	}
}

func TestCounts_Add_shouldSumEveryField(t *testing.T) {
	a := missing.Counts{Records: 1,
		StageEnd: missing.StageEndCounts{1, 2, 3, 4, 5},
		Residual: missing.ResidualCounts{6, 7, 8, 9},
		Subject:  missing.SubjectCounts{10, 11, 12, 13, 14, 15, 16, 17},
		Overfit:  missing.OverfitCounts{18, 19, 20}}
	b := missing.Counts{Records: 100,
		StageEnd: missing.StageEndCounts{100, 200, 300, 400, 500},
		Residual: missing.ResidualCounts{600, 700, 800, 900},
		Subject:  missing.SubjectCounts{1000, 1100, 1200, 1300, 1400, 1500, 1600, 1700},
		Overfit:  missing.OverfitCounts{1800, 1900, 2000}}
	want := missing.Counts{Records: 101,
		StageEnd: missing.StageEndCounts{101, 202, 303, 404, 505},
		Residual: missing.ResidualCounts{606, 707, 808, 909},
		Subject:  missing.SubjectCounts{1010, 1111, 1212, 1313, 1414, 1515, 1616, 1717},
		Overfit:  missing.OverfitCounts{1818, 1919, 2020}}
	if got := a.Add(b); got != want {
		t.Errorf("want %+v, got %+v", want, got)
	}
}
