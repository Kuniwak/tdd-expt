// Package dataset turns trial records into the rows the analysis reads
// (analysis/model.R, analysis/secondary.R): one row per trial, stage and
// cost metric (formal-plan.md 1.10, 1.11, 2.1), with the per-stage and
// per-trial values the secondary outcomes need (2.6).
package dataset

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Row is the cost of one stage of one trial in one metric. Cens is true for
// the stage a trial was truncated at; its cost is then a lower bound.
// Stage and Reached number the stages in the order the trial's plan runs
// them: the stages' own numbers with every stage, 1..n after a cut
// (formal-plan.md 3.4, G75).
//
// Metric is "tok" (dollars at the price table) or "time" (seconds), and,
// when the trial's turns are read, the token cost by kind (formal-plan.md
// 1.10, 2.6): "tok_input", "tok_output", "tok_cache_read" and
// "tok_cache_write" (dollars at the price table of the record's model, cost.RecordModel), "tok_nocw" without the cache
// writes (DR-067) and "tok_nocr" without the cache reads (4.2, condition 2).
//
// The other fields repeat on every metric row of the stage or the trial:
// SendBacks is f_r(k), the counterexamples sent back at the stage (2.6);
// Q and QOld are the stage-end disagreement rate and its old inputs
// (regression, DR-106 metric 1) from stage-end.tsv; Residual is the
// residual defect rate of the trial from residual.tsv (DR-074); Reached is
// the last stage reached and Completed whether the trial passed its last
// stage; Interventions and UsageLimits count the trial's interrupted tool
// calls and usage-limit stops. A value not measured is NaN, written NA.
type Row struct {
	Pair   string
	Trial  string
	Group  int // 1 for T, 0 for C (ITT: the assigned group)
	Type   string
	Stage  int
	Metric string
	Cost   float64
	Cens   bool

	SendBacks                  int
	Q, QOld, Residual          float64
	Reached                    int
	Completed                  bool
	Interventions, UsageLimits int
}

// Kinds is the token cost of a stage by kind, in dollars.
type Kinds struct {
	Input, Output, CacheRead, CacheWrite float64
}

// Quality is the stage-end disagreement rate q_r(k) and its old inputs.
type Quality struct {
	Q, QOld float64
}

// Extra holds what a trial record adds to its summary: the token cost by
// kind per stage (nil when the turns were not read), the stage-end rates
// per stage and the residual defect rate (NaN when not measured).
type Extra struct {
	// Plan is the plan of stages the trial ran (its stage-plan.txt); the
	// rows number the stages in the order it runs them, the k of the
	// analysis after a cut (formal-plan.md 3.4, G75). The zero value is
	// stage.Full, whose order is the stages' numbers.
	Plan      stage.Plan
	Breakdown map[int]Kinds
	StageEnd  map[int]Quality
	Residual  float64
}

// Accepted is one line of done.txt written by scripts/pairs.sh: the pair,
// its request type, and the attempt whose records are used.
type Accepted struct {
	Pair, Type, Attempt string
}

// ReadDone reads done.txt.
func ReadDone(r io.Reader) ([]Accepted, error) {
	var out []Accepted
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		if len(f) != 3 {
			return nil, fmt.Errorf("dataset: malformed done.txt line %q", sc.Text())
		}
		out = append(out, Accepted{Pair: f[0], Type: f[1], Attempt: f[2]})
	}
	return out, sc.Err()
}

// FirstPairs returns the first n accepted pairs by pair number. A missing
// pair is replaced by running the next pair number, so the pilot's decision
// uses the first five (or ten) accepted pairs (assumption G33).
func FirstPairs(acc []Accepted, n int) ([]Accepted, error) {
	sorted := append([]Accepted(nil), acc...)
	num := func(a Accepted) int { v, _ := strconv.Atoi(a.Pair); return v }
	sort.SliceStable(sorted, func(i, j int) bool { return num(sorted[i]) < num(sorted[j]) })
	if len(sorted) < n {
		return nil, fmt.Errorf("dataset: %d accepted pairs, %d needed; run the next pair numbers", len(sorted), n)
	}
	return sorted[:n], nil
}

// Rows converts one trial's summary into rows of tok and time, with
// nothing measured beyond the summary.
func Rows(pair, typ, group string, s trial.Summary) []Row {
	return RowsWith(pair, typ, group, s, Extra{Residual: math.NaN()})
}

// RowsWith converts one trial's summary and the values of its record into
// rows.
func RowsWith(pair, typ, group string, s trial.Summary, x Extra) []Row {
	g := 0
	if group == "T" {
		g = 1
	}
	var stages []int
	for k := range s.PerStage {
		stages = append(stages, k)
	}
	// A trial truncated before it sent a turn of its stage, when the trials
	// ended (DR-120, G139), has no cost of the stage; the stage still has
	// its rows, censored at cost 0 (G145).
	if _, ok := s.PerStage[s.Stage]; s.Outcome == trial.TruncatedAt && !ok {
		stages = append(stages, s.Stage)
	}
	sort.Ints(stages)
	var out []Row
	for _, k := range stages {
		c := s.PerStage[k]
		q, ok := x.StageEnd[k]
		if !ok {
			q = Quality{Q: math.NaN(), QOld: math.NaN()}
		}
		base := Row{Pair: pair, Trial: pair + "-" + group, Group: g, Type: typ, Stage: x.Plan.Position(k),
			Cens: s.Outcome == trial.TruncatedAt && k == s.Stage, SendBacks: s.SendBacks[k], Q: q.Q, QOld: q.QOld,
			Residual: x.Residual, Reached: x.Plan.Position(s.Stage), Completed: s.Outcome == trial.Completed,
			Interventions: s.Interventions, UsageLimits: s.UsageLimits}
		metric := func(m string, v float64) Row { r := base; r.Metric, r.Cost = m, v; return r }
		out = append(out, metric("tok", c.Tok), metric("time", c.Time.Seconds()))
		if x.Breakdown == nil {
			continue
		}
		b := x.Breakdown[k]
		out = append(out,
			metric("tok_nocw", b.Input+b.Output+b.CacheRead), metric("tok_nocr", b.Input+b.Output+b.CacheWrite),
			metric("tok_input", b.Input), metric("tok_output", b.Output),
			metric("tok_cache_read", b.CacheRead), metric("tok_cache_write", b.CacheWrite))
	}
	return out
}

// KindsOf prices a turn's tokens, every model's, by kind.
func KindsOf(tokens map[string]cost.Tokens, p cost.Prices) Kinds {
	var k Kinds
	for _, t := range tokens {
		k.Input += float64(t.Input) * p.Input / 1e6
		k.Output += float64(t.Output) * p.Output / 1e6
		k.CacheRead += float64(t.CacheRead) * p.CacheRead / 1e6
		k.CacheWrite += (float64(t.CacheWrite5m)*p.CacheWrite5m + float64(t.CacheWrite1h)*p.CacheWrite1h) / 1e6
	}
	return k
}

// ReadBreakdown sums the token cost by kind of the turns of each stage in
// turns.jsonl, at the subject model's prices; a model priced by the length
// of each call's prompt is priced from the turn's calls (G153).
func ReadBreakdown(path string, m cost.Model) (map[int]Kinds, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[int]Kinds{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		var e struct {
			Stage int
			Turn  struct {
				Tokens map[string]cost.Tokens
				Calls  []cost.Tokens
			}
		}
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, err
		}
		k, t := out[e.Stage], KindsOf(e.Turn.Tokens, m.Prices)
		if m.Tiered() {
			t = Kinds{}
			for _, c := range e.Turn.Calls {
				u := KindsOf(map[string]cost.Tokens{"": c}, m.CallPrices(c))
				t = Kinds{t.Input + u.Input, t.Output + u.Output, t.CacheRead + u.CacheRead, t.CacheWrite + u.CacheWrite}
			}
		}
		out[e.Stage] = Kinds{k.Input + t.Input, k.Output + t.Output, k.CacheRead + t.CacheRead, k.CacheWrite + t.CacheWrite}
	}
	return out, sc.Err()
}

// readColumns reads a TSV with a header into rows of named fields; an
// absent file has no rows.
func readColumns(path string) ([]map[string]string, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	header := strings.Split(lines[0], "\t")
	var out []map[string]string
	for _, line := range lines[1:] {
		f := strings.Split(line, "\t")
		r := map[string]string{}
		for i, h := range header {
			if i < len(f) {
				r[h] = f[i]
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// number reads a value of a TSV; NA, an empty field or a bad number is NaN.
func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// ReadStageEnd reads q and q_old per stage from stage-end.tsv of
// cmd/stageend; an absent file has no stages.
func ReadStageEnd(path string) (map[int]Quality, error) {
	rows, err := readColumns(path)
	if err != nil {
		return nil, err
	}
	out := map[int]Quality{}
	for _, r := range rows {
		k, err := strconv.Atoi(r["stage"])
		if err != nil {
			return nil, fmt.Errorf("dataset: %s: bad stage %q", filepath.Base(path), r["stage"])
		}
		out[k] = Quality{Q: number(r["q"]), QOld: number(r["q_old"])}
	}
	return out, nil
}

// ReadResidual reads the residual defect rate from residual.tsv of
// cmd/stageend; NaN when the file is absent or the copy could not be loaded.
func ReadResidual(path string) (float64, error) {
	rows, err := readColumns(path)
	if err != nil || len(rows) == 0 {
		return math.NaN(), err
	}
	return number(rows[0]["q"]), nil
}

// Load reads every accepted pair of a runs directory.
func Load(runs string) ([]Row, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	acc, err := ReadDone(f)
	if err != nil {
		return nil, err
	}
	var rows []Row
	for _, a := range acc {
		ts, err := layout.Groups(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return nil, err
		}
		for _, tr := range ts {
			g, rec := tr.Group, tr.Dir
			r, err := loadRecord(rec, a, g)
			if err != nil {
				// Name the record by pair and attempt only (blinding, G42).
				return nil, blind.Error(rec, err)
			}
			rows = append(rows, r...)
		}
	}
	return rows, nil
}

// loadRecord reads the rows of one trial record.
func loadRecord(rec string, a Accepted, g string) ([]Row, error) {
	b, err := os.ReadFile(filepath.Join(rec, "summary.json"))
	if err != nil {
		return nil, err
	}
	var s struct {
		Summary trial.Summary `json:"summary"`
		Error   string        `json:"error"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	var x Extra
	if x.Plan, err = stage.RecordPlan(rec); err != nil {
		return nil, err
	}
	name, err := cost.RecordModel(rec)
	if err != nil {
		return nil, err
	}
	m, err := cost.ModelPrices(name)
	if err != nil {
		return nil, err
	}
	if x.Breakdown, err = ReadBreakdown(filepath.Join(rec, "turns.jsonl"), m); err != nil {
		return nil, err
	}
	if x.StageEnd, err = ReadStageEnd(filepath.Join(rec, "stage-end.tsv")); err != nil {
		return nil, err
	}
	if x.Residual, err = ReadResidual(filepath.Join(rec, "residual.tsv")); err != nil {
		return nil, err
	}
	return RowsWith(a.Pair, a.Type, g, s.Summary, x), nil
}

// WriteTSV writes the rows with a header.
func WriteTSV(w io.Writer, rows []Row) error {
	if _, err := fmt.Fprintln(w, "pair\ttrial\tgroup\ttype\tstage\tmetric\tcost\tcens\tsendbacks\tq\tq_old\tresidual\treached\tcompleted\tinterventions\tusage_limits"); err != nil {
		return err
	}
	flag := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	na := func(v float64) string {
		if math.IsNaN(v) {
			return "NA"
		}
		return strconv.FormatFloat(v, 'g', 17, 64)
	}
	for _, r := range rows {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%d\t%s\t%.17g\t%d\t%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d\n",
			r.Pair, r.Trial, r.Group, r.Type, r.Stage, r.Metric, r.Cost, flag(r.Cens),
			r.SendBacks, na(r.Q), na(r.QOld), na(r.Residual), r.Reached, flag(r.Completed), r.Interventions, r.UsageLimits); err != nil {
			return err
		}
	}
	return nil
}

// ResendCount counts, for one kind of error and one group ("both" when
// pooled), the turns that Claude Code ended with an error and the harness
// sent again (DR-093, DR-114), and the trial records truncated while such
// a turn was being sent again, by the kind of the record's last turn.
type ResendCount struct {
	Kind, Group      string
	Turns, Truncated int
}

// Resends counts, over every attempt of a runs directory (accepted or
// redone), the turns of turns.jsonl that ended with an error
// (session.Turn.EndedWithError) per kind of error and group, with the
// records truncated at such a turn (assumption G76). The kind is the turn's
// error as Claude Code gave it, or "unknown" without one. pooled sums the
// groups (the pilot, whose groups are not looked at). Sorted by kind, then
// group.
func Resends(runs string, pooled bool) ([]ResendCount, error) {
	attempts, err := filepath.Glob(filepath.Join(runs, "pair*", "attempt*"))
	if err != nil {
		return nil, err
	}
	counts := map[[2]string]*ResendCount{}
	at := func(kind, group string) *ResendCount {
		if pooled {
			group = "both"
		}
		k := [2]string{kind, group}
		if counts[k] == nil {
			counts[k] = &ResendCount{Kind: kind, Group: group}
		}
		return counts[k]
	}
	for _, a := range attempts {
		if fi, err := os.Stat(a); err != nil || !fi.IsDir() {
			continue
		}
		ts, err := layout.Groups(a)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			last, err := errorTurns(t.Dir, func(kind string) { at(kind, t.Group).Turns++ })
			if err != nil {
				return nil, blind.Error(t.Dir, err)
			}
			if last == "" {
				continue
			}
			var s struct {
				Summary trial.Summary `json:"summary"`
			}
			b, err := os.ReadFile(filepath.Join(t.Dir, "summary.json"))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err == nil {
				err = json.Unmarshal(b, &s)
			}
			if err != nil {
				return nil, blind.Error(t.Dir, err)
			}
			if s.Summary.Outcome == trial.TruncatedAt {
				at(last, t.Group).Truncated++
			}
		}
	}
	var out []ResendCount
	for _, c := range counts {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Group < out[j].Group
	})
	return out, nil
}

// errorTurns calls count with the kind of every turn of a record's
// turns.jsonl that ended with an error, and returns the kind of the last
// turn if it ended with an error, or "". A record without turns.jsonl has
// none.
func errorTurns(rec string, count func(kind string)) (last string, err error) {
	f, err := os.Open(filepath.Join(rec, "turns.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		var e struct{ Turn session.Turn }
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return "", err
		}
		last = ""
		if e.Turn.EndedWithError() {
			last = e.Turn.Error
			if last == "" {
				last = "unknown"
			}
			count(last)
		}
	}
	return last, sc.Err()
}

// WriteResends writes the counts as TSV with a header; a newline or a tab in
// a kind is written as \n or \t.
func WriteResends(w io.Writer, counts []ResendCount) error {
	if _, err := fmt.Fprintln(w, "kind\tgroup\tturns\ttruncated"); err != nil {
		return err
	}
	for _, c := range counts {
		kind := strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(c.Kind)
		if _, err := fmt.Fprintf(w, "%s\t%s\t%d\t%d\n", kind, c.Group, c.Turns, c.Truncated); err != nil {
			return err
		}
	}
	return nil
}
