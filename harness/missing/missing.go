// Package missing counts, pooled over both groups, the stage ends whose
// post-trial measurements could not be made (formal-plan.md 2.6,
// assumptions G56 and G64): the stage-end disagreement rate and the
// residual defect rate (cmd/stageend), the subject's own tests
// (cmd/subjecttests) and the counterexamples written into the body
// (cmd/overfit). The pilot checks only that these are measured, without
// looking at the groups.
package missing

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// StageEndCounts counts the stage ends for q_r(k).
type StageEndCounts struct{ StageEnds, Measured, Restored, LoadError, NoRow int }

// ResidualCounts counts the trials that passed the last stage of their plan
// (43 unless a cut removed it).
type ResidualCounts struct{ Eligible, Measured, LoadError, NoRow int }

// SubjectCounts counts the stage ends for the subject's tests.
type SubjectCounts struct {
	StageEnds, NoRow, NoTests, Unrunnable, CoverageOnly, Measured int
	CoverageUnobserved, ExpectationUndefined                      int
}

// OverfitCounts counts the stage ends for the detection.
type OverfitCounts struct{ StageEnds, Measured, NoRow int }

// Counts holds every count.
type Counts struct {
	Records  int
	StageEnd StageEndCounts
	Residual ResidualCounts
	Subject  SubjectCounts
	Overfit  OverfitCounts
}

// Count counts one trial record: its passed stage ends (metrics.StageEnds)
// against the rows the tools wrote. A file that is absent leaves every
// stage end without a row; rows of stages the trial did not pass are
// ignored, and the last row of a stage wins.
func Count(rec string) (Counts, error) {
	stages, _, err := metrics.StageEnds(rec)
	if err != nil {
		return Counts{}, err
	}
	plan, err := stage.RecordPlan(rec)
	if err != nil {
		return Counts{}, err
	}
	c := Counts{Records: 1}
	se, err := readTSV(filepath.Join(rec, "stage-end.tsv"))
	if err != nil {
		return Counts{}, err
	}
	of, err := readTSV(filepath.Join(rec, "overfit.tsv"))
	if err != nil {
		return Counts{}, err
	}
	st, err := readJSONL(filepath.Join(rec, "subject-tests.jsonl"))
	if err != nil {
		return Counts{}, err
	}
	for _, k := range stages {
		c.StageEnd.StageEnds++
		switch r, ok := se[k]; {
		case !ok:
			c.StageEnd.NoRow++
		case r["load_error"] == "1":
			c.StageEnd.LoadError++
		default:
			c.StageEnd.Measured++
			if r["restored"] == "1" {
				c.StageEnd.Restored++
			}
		}
		c.Overfit.StageEnds++
		if _, ok := of[k]; ok {
			c.Overfit.Measured++
		} else {
			c.Overfit.NoRow++
		}
		c.Subject.StageEnds++
		r, ok := st[k]
		if !ok {
			c.Subject.NoRow++
			continue
		}
		switch r.Status {
		case "none":
			c.Subject.NoTests++
		case "unrunnable":
			c.Subject.Unrunnable++
		case "coverage-only":
			c.Subject.CoverageOnly++
		default:
			c.Subject.Measured++
			if r.ExpectJudged == 0 {
				c.Subject.ExpectationUndefined++
			}
		}
		if (r.Status == "coverage-only" || r.Status == "measured") && !r.CoverageObserved {
			c.Subject.CoverageUnobserved++
		}
	}
	if len(stages) > 0 && stages[len(stages)-1] == plan.Last() {
		c.Residual.Eligible++
		res, err := readTSV(filepath.Join(rec, "residual.tsv"))
		if err != nil {
			return Counts{}, err
		}
		switch r, ok := res[plan.Last()]; {
		case !ok:
			c.Residual.NoRow++
		case r["load_error"] == "1":
			c.Residual.LoadError++
		default:
			c.Residual.Measured++
		}
	}
	return c, nil
}

// readTSV reads a TSV with a header and a stage column into rows by stage;
// an absent file has no rows.
func readTSV(path string) (map[int]map[string]string, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[int]map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[int]map[string]string{}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	header := strings.Split(lines[0], "\t")
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		r := map[string]string{}
		for i, h := range header {
			if i < len(f) {
				r[h] = f[i]
			}
		}
		k, err := strconv.Atoi(r["stage"])
		if err != nil {
			return nil, fmt.Errorf("missing: %s: bad stage %q", filepath.Base(path), r["stage"])
		}
		out[k] = r
	}
	return out, nil
}

// subjectRow is what the counts need from a line of subject-tests.jsonl.
type subjectRow struct {
	Stage            int    `json:"stage"`
	Status           string `json:"status"`
	CoverageObserved bool   `json:"coverage_observed"`
	ExpectJudged     int    `json:"expect_judged"`
}

func readJSONL(path string) (map[int]subjectRow, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[int]subjectRow{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[int]subjectRow{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var r subjectRow
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("missing: %s: %w", filepath.Base(path), err)
		}
		out[r.Stage] = r
	}
	return out, sc.Err()
}

// Add returns the sum.
func (c Counts) Add(d Counts) Counts {
	return Counts{
		Records: c.Records + d.Records,
		StageEnd: StageEndCounts{c.StageEnd.StageEnds + d.StageEnd.StageEnds, c.StageEnd.Measured + d.StageEnd.Measured,
			c.StageEnd.Restored + d.StageEnd.Restored, c.StageEnd.LoadError + d.StageEnd.LoadError, c.StageEnd.NoRow + d.StageEnd.NoRow},
		Residual: ResidualCounts{c.Residual.Eligible + d.Residual.Eligible, c.Residual.Measured + d.Residual.Measured,
			c.Residual.LoadError + d.Residual.LoadError, c.Residual.NoRow + d.Residual.NoRow},
		Subject: SubjectCounts{c.Subject.StageEnds + d.Subject.StageEnds, c.Subject.NoRow + d.Subject.NoRow,
			c.Subject.NoTests + d.Subject.NoTests, c.Subject.Unrunnable + d.Subject.Unrunnable,
			c.Subject.CoverageOnly + d.Subject.CoverageOnly, c.Subject.Measured + d.Subject.Measured,
			c.Subject.CoverageUnobserved + d.Subject.CoverageUnobserved, c.Subject.ExpectationUndefined + d.Subject.ExpectationUndefined},
		Overfit: OverfitCounts{c.Overfit.StageEnds + d.Overfit.StageEnds, c.Overfit.Measured + d.Overfit.Measured, c.Overfit.NoRow + d.Overfit.NoRow},
	}
}

// Format writes the counts as TSV (measure, item, count), with no pair and
// no group.
func (c Counts) Format() string {
	var b strings.Builder
	b.WriteString("measure\titem\tcount\n")
	row := func(m, item string, n int) { fmt.Fprintf(&b, "%s\t%s\t%d\n", m, item, n) }
	row("records", "trials", c.Records)
	row("stage_end", "stage_ends", c.StageEnd.StageEnds)
	row("stage_end", "measured", c.StageEnd.Measured)
	row("stage_end", "measured_after_restore", c.StageEnd.Restored)
	row("stage_end", "load_error", c.StageEnd.LoadError)
	row("stage_end", "no_row", c.StageEnd.NoRow)
	row("residual", "eligible", c.Residual.Eligible)
	row("residual", "measured", c.Residual.Measured)
	row("residual", "load_error", c.Residual.LoadError)
	row("residual", "no_row", c.Residual.NoRow)
	row("subject_tests", "stage_ends", c.Subject.StageEnds)
	row("subject_tests", "no_row", c.Subject.NoRow)
	row("subject_tests", "no_tests", c.Subject.NoTests)
	row("subject_tests", "unrunnable", c.Subject.Unrunnable)
	row("subject_tests", "coverage_only", c.Subject.CoverageOnly)
	row("subject_tests", "measured", c.Subject.Measured)
	row("subject_tests", "coverage_unobserved", c.Subject.CoverageUnobserved)
	row("subject_tests", "expectation_undefined", c.Subject.ExpectationUndefined)
	row("overfit", "stage_ends", c.Overfit.StageEnds)
	row("overfit", "measured", c.Overfit.Measured)
	row("overfit", "no_row", c.Overfit.NoRow)
	return b.String()
}

// Runs counts both trials of every accepted pair of a runs directory
// (done.txt) and returns the pooled counts. An error names the record by
// pair and attempt only (blinding, G42).
func Runs(runs string) (Counts, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return Counts{}, err
	}
	accepted, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		return Counts{}, err
	}
	var total Counts
	for _, a := range accepted {
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return Counts{}, err
		}
		for _, rec := range recs {
			c, err := Count(rec)
			if err != nil {
				return Counts{}, blind.Error(rec, err)
			}
			total = total.Add(c)
		}
	}
	return total, nil
}
