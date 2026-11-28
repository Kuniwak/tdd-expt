// Command pertest measures the coverage of the body by each test the fixed
// agent of cmd/testability wrote, run on its own (assumptions-goal2.md G156,
// G157). It reads the tests kept under testability/<stage>/written of each
// record and appends one JSON line per stage to pertest.jsonl in the record:
// the stage, the framework, every test's covered and total branches and
// statements, and the medians of their shares of the body.
//
// Usage: pertest [-stages 11,15,20] <record dir>...
// Without -stages, every stage with kept tests is measured. Stages already in
// pertest.jsonl are skipped; a record whose measurement fails keeps the error
// in pertest-error.txt and is skipped when run again. Only counts are
// printed, never a record's path (blinding, G42).
//
// Run it only while no trial or other measurement runs (DR-126, G157).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/replay"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

const (
	rowsFile  = "pertest.jsonl"
	errorFile = "pertest-error.txt"
)

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	stagesFlag := flag.String("stages", "", "comma-separated stages to measure (default: every stage with kept tests)")
	flag.Parse()
	var only []int
	for _, s := range strings.Split(*stagesFlag, ",") {
		if k, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			only = append(only, k)
		}
	}
	allow := readDomains(filepath.Join(*harness, "env", "allow-domains.txt"))
	proxy := readDomains(filepath.Join(*harness, "env", "proxy-domains.txt"))
	failed := 0
	for _, rec := range flag.Args() {
		if err := once(rec, func(rec string) error { return record(*harness, rec, only, allow, proxy) }); err != nil {
			failed++
			fmt.Fprintln(os.Stderr, err)
		}
	}
	fmt.Fprintf(os.Stderr, "pertest: %d of %d records failed\n", failed, len(flag.Args()))
}

// once measures rec unless it failed before, and keeps a new error in it.
func once(rec string, measure func(string) error) error {
	if b, err := os.ReadFile(filepath.Join(rec, errorFile)); err == nil {
		return fmt.Errorf("failed before: %s", strings.TrimSpace(string(b)))
	}
	err := measure(rec)
	if err == nil {
		return nil
	}
	kept := os.WriteFile(filepath.Join(rec, errorFile), []byte(blind.Error(rec, err).Error()+"\n"), 0o644)
	return blind.Error(rec, errors.Join(err, kept))
}

func record(harness, rec string, only []int, allow, proxy []string) error {
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return err
	}
	script, err := filepath.Abs(filepath.Join(harness, "metrics", "static.mjs"))
	if err != nil {
		return err
	}
	statics, err := metrics.RunStatic(env.AgentImage, script, dirs)
	if err != nil {
		return err
	}
	done, err := measured(filepath.Join(rec, rowsFile))
	if err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(rec, rowsFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	for i, k := range stages {
		written := filepath.Join(rec, "testability", strconv.Itoa(k), "written")
		if done[k] || (len(only) > 0 && !slices.Contains(only, k)) {
			continue
		}
		if _, err := os.Stat(written); err != nil {
			continue // no tests kept for this stage
		}
		var body []string
		for _, f := range statics[i].Files {
			body = append(body, f.Path)
		}
		row, err := measure(harness, written, body, allow, proxy)
		if err != nil {
			return fmt.Errorf("stage %d: %w", k, err)
		}
		row["stage"] = k
		b, _ := json.Marshal(row)
		if _, err := out.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func measure(harness, written string, body, allow, proxy []string) (map[string]any, error) {
	tr, err := env.UpImage(env.LocalDocker, "tdd-expt-metrics:latest", allow, proxy)
	if err != nil {
		return nil, err
	}
	defer tr.Down()
	reporters, err := filepath.Abs(filepath.Join(harness, "replay", "reporters"))
	if err != nil {
		return nil, err
	}
	m := testability.Measurer{Runner: replay.Runner{Trial: tr, ReportersDir: reporters, Timeout: 120 * time.Second}}
	if err := m.Prepare(); err != nil {
		return nil, err
	}
	script := ""
	if b, err := os.ReadFile(filepath.Join(written, "package.json")); err == nil {
		var pj struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(b, &pj) == nil {
			script = pj.Scripts["test"]
		}
	}
	f := replay.Detect(script)
	row := map[string]any{"framework": f}
	if f != replay.NodeTest && f != replay.Vitest {
		return row, nil
	}
	tests, err := m.PerTestCoverage(written, body, f)
	if err != nil {
		return nil, err
	}
	row["per_test"] = tests
	row["summary"] = summarize(tests)
	return row, nil
}

// measured returns the stages already in the rows file.
func measured(path string) (map[int]bool, error) {
	out := map[int]bool{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		var row struct {
			Stage *int `json:"stage"`
		}
		if json.Unmarshal([]byte(line), &row) == nil && row.Stage != nil {
			out[*row.Stage] = true
		}
	}
	return out, nil
}

func readDomains(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(strings.SplitN(line, "#", 2)[0]); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}
