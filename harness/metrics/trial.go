package metrics

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// StageEnds returns, for each stage the trial completed, the subject copy of
// the stage's last scoring (G2), in stage order. A stage is completed when
// its last scoring found no counterexample; a truncated stage is left out.
func StageEnds(rec string) (stages []int, dirs []string, err error) {
	entries, err := os.ReadDir(filepath.Join(rec, "scoring"))
	if err != nil {
		return nil, nil, err
	}
	last, lastN := map[int]string{}, map[int]int{}
	for _, e := range entries {
		var k, n int
		if _, err := fmt.Sscanf(e.Name(), "%d-%d", &k, &n); err != nil || !e.IsDir() {
			continue
		}
		if cur, ok := lastN[k]; !ok || n > cur {
			last[k], lastN[k] = e.Name(), n
		}
	}
	for k, name := range last {
		b, err := os.ReadFile(filepath.Join(rec, "scoring", name, "score.json"))
		if err != nil {
			continue // the scoring did not finish
		}
		var s struct {
			Result struct {
				Counterexample json.RawMessage
			} `json:"result"`
		}
		if json.Unmarshal(b, &s) != nil || (len(s.Result.Counterexample) > 0 && string(s.Result.Counterexample) != "null") {
			continue
		}
		stages = append(stages, k)
	}
	sort.Ints(stages)
	for _, k := range stages {
		dirs = append(dirs, filepath.Join(rec, "scoring", last[k], "subject"))
	}
	return stages, dirs, nil
}

// RunStatic runs static.mjs on each directory in one container of the agent
// image (Node and TypeScript of the harness, no network).
func RunStatic(image, script string, dirs []string) ([]Static, error) {
	args := []string{"run", "--rm", "--network", "none", "-v", script + ":/m/static.mjs:ro",
		"-e", "TYPESCRIPT=/usr/local/lib/node_modules/typescript", "--entrypoint", "sh"}
	var loop strings.Builder
	loop.WriteString("for d in")
	for i, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, err
		}
		args = append(args, "-v", abs+":/s/"+strconv.Itoa(i)+":ro")
		loop.WriteString(" /s/" + strconv.Itoa(i))
	}
	loop.WriteString("; do node /m/static.mjs $d || echo '{\"error\":true}'; done")
	args = append(args, image, "-c", loop.String())
	cmd := exec.Command("docker", args...)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("metrics: static: %w: %s", err, errb.String())
	}
	var result []Static
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var s struct {
			Static
			Error bool `json:"error"`
		}
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			return nil, err
		}
		if s.Error {
			return nil, fmt.Errorf("metrics: static.mjs failed: %s", errb.String())
		}
		result = append(result, s.Static)
	}
	if len(result) != len(dirs) {
		return nil, fmt.Errorf("metrics: want %d results, got %d", len(dirs), len(result))
	}
	return result, nil
}

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// Diff returns the line changes of path between two directories; oldDir may
// be empty (stage 1: everything is added).
func Diff(oldDir, newDir, path string) (Change, error) {
	c := Change{Path: path}
	a, b := "/dev/null", "/dev/null"
	if oldDir != "" {
		if _, err := os.Stat(filepath.Join(oldDir, path)); err == nil {
			a = filepath.Join(oldDir, path)
		}
	}
	if _, err := os.Stat(filepath.Join(newDir, path)); err == nil {
		b = filepath.Join(newDir, path)
	}
	out, err := exec.Command("git", "diff", "--no-index", "--no-color", "-U0", "--", a, b).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
			return c, fmt.Errorf("metrics: diff %s: %w", path, err)
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		m := hunk.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		os, on := atoi(m[1]), count(m[2])
		ns, nn := atoi(m[3]), count(m[4])
		for i := 0; i < on; i++ {
			c.Removed = append(c.Removed, os+i)
		}
		for i := 0; i < nn; i++ {
			c.Added = append(c.Added, ns+i)
		}
	}
	return c, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func count(s string) int {
	if s == "" {
		return 1
	}
	return atoi(s)
}

// LineCount returns the number of lines of a file (0 when absent).
func LineCount(path string) int {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return 0
	}
	n := bytes.Count(b, []byte("\n"))
	if b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// Row is the metrics of one stage end of a trial.
type Row struct {
	Stage int
	Values
}

// Trial computes the metrics at every stage end of a trial record.
func Trial(rec, image, script string) ([]Row, error) {
	stages, dirs, err := StageEnds(rec)
	if err != nil {
		return nil, err
	}
	statics, err := RunStatic(image, script, dirs)
	if err != nil {
		return nil, err
	}
	within, withSnaps, err := ReworkWithinRecord(rec)
	if err != nil {
		return nil, err
	}
	var rows []Row
	var history [][]string
	prev, prevDir := Static{}, ""
	for i, k := range stages {
		v := StaticValues(statics[i])
		paths := map[string]bool{}
		for _, f := range prev.Files {
			paths[f.Path] = true
		}
		for _, f := range statics[i].Files {
			paths[f.Path] = true
		}
		oldLines := map[string]int{}
		var changes []Change
		for p := range paths {
			if prevDir != "" {
				oldLines[p] = LineCount(filepath.Join(prevDir, p))
			}
			c, err := Diff(prevDir, dirs[i], p)
			if err != nil {
				return nil, err
			}
			changes = append(changes, c)
		}
		units, err := CountTests(dirs[i])
		if err != nil {
			return nil, err
		}
		v.TestFiles, v.TestSuites, v.TestCases = float64(units.Files), float64(units.Suites), float64(units.Cases)
		c := ChangeValues(prev, statics[i], oldLines, changes, history)
		v.TouchedFiles, v.TouchedFunctions, v.Rework, v.CoChange = c.TouchedFiles, c.TouchedFunctions, c.Rework, c.CoChange
		v.TouchedFunctionShare, v.NewFunctionLines = c.TouchedFunctionShare, c.NewFunctionLines
		v.ReworkWithin, v.BranchSwitches = math.NaN(), math.NaN()
		if w, ok := within[k]; ok && withSnaps {
			v.ReworkWithin, v.BranchSwitches = w.Share(), float64(w.BranchSwitches)
		}
		history = append(history, c.Touched)
		rows = append(rows, Row{Stage: k, Values: v})
		prev, prevDir = statics[i], dirs[i]
	}
	Growth(rows)
	return rows, nil
}

// Growth sets McCabeMaxGrowth and McCabeMaxGrowthPos of rows in stage order
// (audit 2). An undefined McCabeMax (no functions) counts as 0. The plain
// sum of the steps would only repeat McCabeMax, so the cumulative value sums
// the rises: it keeps the growth of a function that was later split.
//
// It also sets the steps of the test units and of NamedFunctions (DR-102),
// counted from nothing before the first row.
func Growth(rows []Row) {
	prev, rises := 0.0, 0.0
	var before Values
	for i := range rows {
		v := &rows[i].Values
		v.TestFilesGrowth, v.TestSuitesGrowth = v.TestFiles-before.TestFiles, v.TestSuites-before.TestSuites
		v.TestCasesGrowth, v.NamedFunctionsGrowth = v.TestCases-before.TestCases, v.NamedFunctions-before.NamedFunctions
		before = *v
		m := rows[i].McCabeMax
		if math.IsNaN(m) {
			m = 0
		}
		step := m - prev
		rises += max(step, 0)
		rows[i].McCabeMaxGrowth, rows[i].McCabeMaxGrowthPos = step, rises
		prev = m
	}
}
