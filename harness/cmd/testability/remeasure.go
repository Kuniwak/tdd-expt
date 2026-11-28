package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// remeasuredBy marks a row measured again with the fixed tools (DR-136 and
// its addendum: the first pass, "DR-136", fixed only the strict tsc of the
// body).
const remeasuredBy = "DR-136.2"

// remeasureRows measures again, once, the rows whose coverage was not
// observed or whose tests logged no call of parse, and whose tests are kept
// (DR-136): measure replaces the fields of coverage, quality and fragility;
// the agent's fields stay. It returns the number of rows measured again.
func remeasureRows(rows []map[string]any, kept func(k int) (string, bool), measure func(written string, k int, row map[string]any) error) (int, error) {
	n := 0
	for _, row := range rows {
		calls, _ := row["calls"].(float64)
		if row["coverage_observed"] != false && calls > 0 || row["remeasured"] == remeasuredBy {
			continue
		}
		s, ok := row["stage"].(float64)
		if !ok {
			continue
		}
		written, ok := kept(int(s))
		if !ok {
			continue
		}
		if err := measure(written, int(s), row); err != nil {
			return n, err
		}
		row["remeasured"] = remeasuredBy
		n++
	}
	return n, nil
}

// remeasure measures again the rows of rec remeasureRows selects, from the tests kept
// under testability/<stage>/written, without the fixed agent (DR-136). The
// rows before it are kept in <rows>-before-dr136.jsonl, once.
func (t tool) remeasure(rec string) error {
	rowsPath := filepath.Join(rec, t.rowsName())
	b, err := os.ReadFile(rowsPath)
	if err != nil {
		return err
	}
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return err
		}
		rows = append(rows, row)
	}
	if t.plan, err = stage.RecordPlan(rec); err != nil {
		return err
	}
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return err
	}
	script, _ := filepath.Abs(filepath.Join(t.harness, "metrics", "static.mjs"))
	var statics []metrics.Static
	kept := func(k int) (string, bool) {
		w := filepath.Join(rec, "testability", strconv.Itoa(k), "written")
		if _, err := os.Stat(w); err != nil || !slices.Contains(stages, k) {
			return "", false
		}
		return w, true
	}
	n, err := remeasureRows(rows, kept, func(written string, k int, row map[string]any) error {
		if statics == nil {
			if statics, err = metrics.RunStatic(env.AgentImage, script, dirs); err != nil {
				return err
			}
		}
		bodyOf := func(i int) []string {
			var b []string
			for _, f := range statics[i].Files {
				b = append(b, f.Path)
			}
			return b
		}
		i := slices.Index(stages, k)
		var next string
		var nextBody []string
		if followedByNext(t.plan, stages, i) {
			next, nextBody = dirs[i+1], bodyOf(i+1)
		}
		scratch, err := os.MkdirTemp("", "testability-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		start := time.Now()
		if err := t.measure(written, bodyOf(i), next, nextBody, k, row, scratch); err != nil {
			return err
		}
		row["remeasure_wall_s"] = time.Since(start).Seconds()
		return nil
	})
	if n == 0 {
		return err
	}
	var out bytes.Buffer
	for _, row := range rows {
		line, _ := json.Marshal(row)
		out.Write(append(line, '\n'))
	}
	before := strings.TrimSuffix(rowsPath, ".jsonl") + "-before-dr136.jsonl"
	if _, statErr := os.Stat(before); os.IsNotExist(statErr) {
		if werr := os.WriteFile(before, b, 0o644); werr != nil {
			return errors.Join(err, werr)
		}
	}
	return errors.Join(err, os.WriteFile(rowsPath, out.Bytes(), 0o644))
}
