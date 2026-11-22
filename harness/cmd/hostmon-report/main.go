// Command hostmon-report summarizes the host monitor's record
// (scripts/hostmon.sh) over each attempt of a pair (assumptions-goal2.md G45).
// An attempt runs from the creation of runs/pair<N>/attempt<M> to its line in
// pairs.log. It reads no group label: only mem.tsv, oom.tsv, the start of the
// lines of pairs.log, and the attempt directories' times (not their
// contents). It prints the values and the conditions of G45 that happened in
// each attempt; a pair so marked is not run again.
//
// Usage: hostmon-report <runs dir>
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/hostmon"
)

const header = "pair\tattempt\tstart\tend\tlogged\tsamples\tpressure_max\tpressure2_s\tvm_mem_max_pct\tswap_max_mb\tswapin_max_rate\toom\tdie\tvm_pid_changed\troot_free_min_kb\tgap_s\texceeded"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: hostmon-report <runs dir>")
		os.Exit(2)
	}
	if err := report(os.Stdout, os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// report prints a row for each attempt of the runs directory.
func report(w io.Writer, runs string) error {
	samples, err := parseFile(filepath.Join(runs, "hostmon", "mem.tsv"), hostmon.ParseMem)
	if err != nil {
		return err
	}
	events, err := parseFile(filepath.Join(runs, "hostmon", "oom.tsv"), hostmon.ParseEvents)
	if err != nil {
		return err
	}
	logged, err := parseFile(filepath.Join(runs, "pairs.log"), hostmon.ParsePairsLog)
	if err != nil {
		return err
	}
	starts, err := attemptStarts(runs)
	if err != nil {
		return err
	}
	var recordEnd int64
	if len(samples) > 0 {
		recordEnd = samples[len(samples)-1].Epoch
	}
	fmt.Fprintln(w, header)
	for _, a := range hostmon.Attempts(starts, logged, recordEnd) {
		fmt.Fprintln(w, row(a, hostmon.Summarize(a.Interval, samples, events)))
	}
	return nil
}

// parseFile parses a file; a missing file is empty, so that an attempt
// without the monitor's record is a gap.
func parseFile[T any](path string, parse func(io.Reader) ([]T, error)) ([]T, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out, err := parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

var (
	pairDir    = regexp.MustCompile(`^pair(\d+)$`)
	attemptDir = regexp.MustCompile(`^attempt(\d+)$`)
)

// attemptStarts reads the creation time of each attempt directory, without
// looking inside it.
func attemptStarts(runs string) (map[hostmon.Key]int64, error) {
	pairs, err := os.ReadDir(runs)
	if err != nil {
		return nil, err
	}
	out := map[hostmon.Key]int64{}
	for _, p := range pairs {
		pm := pairDir.FindStringSubmatch(p.Name())
		if pm == nil || !p.IsDir() {
			continue
		}
		attempts, err := os.ReadDir(filepath.Join(runs, p.Name()))
		if err != nil {
			return nil, err
		}
		for _, a := range attempts {
			am := attemptDir.FindStringSubmatch(a.Name())
			if am == nil || !a.IsDir() {
				continue
			}
			fi, err := a.Info()
			if err != nil {
				return nil, err
			}
			t, err := birthTime(fi)
			if err != nil {
				return nil, err
			}
			pair, _ := strconv.Atoi(pm[1])
			attempt, _ := strconv.Atoi(am[1])
			out[hostmon.Key{Pair: pair, Attempt: attempt}] = t
		}
	}
	return out, nil
}

// row formats an attempt's summary. A value no row of the interval has is
// left empty.
func row(a hostmon.Attempt, s hostmon.Summary) string {
	pressure, vmMem, swap, free := "", "", "", ""
	if s.Samples > 0 {
		pressure = strconv.Itoa(s.PressureMax)
		swap = strconv.FormatFloat(s.SwapMaxMB, 'f', 1, 64)
	}
	if s.HasVMMem {
		vmMem = strconv.FormatFloat(s.VMMemMaxPct, 'f', 1, 64)
	}
	if s.HasRootFree {
		free = strconv.FormatInt(s.RootFreeMinKB, 10)
	}
	exceeded := strings.Join(s.Exceeded(), ",")
	if exceeded == "" {
		exceeded = "-"
	}
	return strings.Join([]string{
		strconv.Itoa(a.Pair), strconv.Itoa(a.Attempt), utc(a.Start), utc(a.End), yesNo(a.Logged),
		strconv.Itoa(s.Samples), pressure, seconds(s.PressureSeconds), vmMem, swap, seconds(s.SwapinMaxRate),
		strconv.Itoa(s.OOM), strconv.Itoa(s.Die), yesNo(s.VMPIDChanged), free, seconds(s.GapSeconds), exceeded,
	}, "\t")
}

func utc(epoch int64) string { return time.Unix(epoch, 0).UTC().Format(time.RFC3339) }

func seconds(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
