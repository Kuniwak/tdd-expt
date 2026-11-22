// Package dataset turns trial records into the rows the analysis reads
// (analysis/model.R): one row per trial, stage and cost metric
// (formal-plan.md 1.10, 1.11, 2.1).
package dataset

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// Row is the cost of one stage of one trial in one metric. Cens is true for
// the stage a trial was truncated at; its cost is then a lower bound.
type Row struct {
	Pair   string
	Trial  string
	Group  int // 1 for T, 0 for C (ITT: the assigned group)
	Type   string
	Stage  int
	Metric string // "tok" (dollars at the price table) or "time" (seconds)
	Cost   float64
	Cens   bool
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

// Rows converts one trial's summary into rows.
func Rows(pair, typ, group string, s trial.Summary) []Row {
	g := 0
	if group == "T" {
		g = 1
	}
	var stages []int
	for k := range s.PerStage {
		stages = append(stages, k)
	}
	sort.Ints(stages)
	var out []Row
	for _, k := range stages {
		c := s.PerStage[k]
		cens := s.Outcome == trial.TruncatedAt && k == s.Stage
		id := pair + "-" + group
		out = append(out,
			Row{Pair: pair, Trial: id, Group: g, Type: typ, Stage: k, Metric: "tok", Cost: c.Tok, Cens: cens},
			Row{Pair: pair, Trial: id, Group: g, Type: typ, Stage: k, Metric: "time", Cost: c.Time.Seconds(), Cens: cens})
	}
	return out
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
		for _, g := range []string{"T", "C"} {
			b, err := os.ReadFile(filepath.Join(runs, "pair"+a.Pair, a.Attempt, g, "summary.json"))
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
			rows = append(rows, Rows(a.Pair, a.Type, g, s.Summary)...)
		}
	}
	return rows, nil
}

// WriteTSV writes the rows with a header.
func WriteTSV(w io.Writer, rows []Row) error {
	if _, err := fmt.Fprintln(w, "pair\ttrial\tgroup\ttype\tstage\tmetric\tcost\tcens"); err != nil {
		return err
	}
	for _, r := range rows {
		cens := 0
		if r.Cens {
			cens = 1
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%d\t%s\t%.17g\t%d\n", r.Pair, r.Trial, r.Group, r.Type, r.Stage, r.Metric, r.Cost, cens); err != nil {
			return err
		}
	}
	return nil
}
