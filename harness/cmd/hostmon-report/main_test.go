package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReport_shouldPrintARowForEachAttemptWithItsValuesAndTheCrossedCriteria(t *testing.T) {
	// setup: an attempt directory made now, its log line 80 seconds later,
	// pressure level 4, the containers at 90% of the virtual machine's memory
	// and 10 GB free on / throughout, and an oom event.
	runs := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runs, "pair1", "attempt1", "T"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(runs, "pair1", "attempt1"))
	if err != nil {
		t.Fatal(err)
	}
	t0, err := birthTime(st)
	if err != nil {
		t.Fatal(err)
	}
	var mem strings.Builder
	mem.WriteString("epoch\tpressure_level\tmemorystatus_level\tswap_used_mb\tswap_total_mb\tcompressor_pages\tswapins\tswapouts\tpageouts\tvm_pid\tvm_rss_kb\tjava\truby\tnode\tvm_footprint_kb\tdocker_mem_mib\troot_free_kb\tvm_mem_total_mib\n")
	for e := t0 - 20; e <= t0+100; e += 10 {
		fmt.Fprintf(&mem, "%d\t4\t10\t512.5\t3072.00\t1\t0\t0\t0\t7\t1\t0\t0\t0\t\t7200.0\t10000000\t8000.0\n", e)
	}
	write(t, filepath.Join(runs, "hostmon", "mem.tsv"), mem.String())
	write(t, filepath.Join(runs, "hostmon", "oom.tsv"), fmt.Sprintf("epoch\tevent\texit_code\n%d\toom\t\n", t0+5))
	end := time.Unix(t0+80, 0).UTC().Format(time.RFC3339)
	write(t, filepath.Join(runs, "pairs.log"), end+" pair 1 attempt 1: faults=[none none ] health=ok\n")

	// exercise
	var out strings.Builder
	err = report(&out, runs)

	// verify
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(t0, 0).UTC().Format(time.RFC3339)
	want := header + "\n" +
		"1\t1\t" + start + "\t" + end + "\tyes\t9\t4\t80\t90.0\t512.5\t0\t1\t0\tno\t10000000\t0\tvm-mem,pressure,oom\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

func TestReport_shouldLeaveTheValuesOfAnAttemptWithoutRowsEmpty(t *testing.T) {
	// setup: no row of mem.tsv in the attempt, no oom.tsv.
	runs := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runs, "pair2", "attempt1"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(runs, "hostmon", "mem.tsv"), "epoch\tpressure_level\tswap_used_mb\tswapins\tvm_pid\troot_free_kb\n")

	// exercise
	var out strings.Builder
	err := report(&out, runs)

	// verify: the attempt without a log line ends at its start, as the record
	// has no row, and the whole is a gap of 0 seconds.
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %q", out.String())
	}
	f := strings.Split(lines[1], "\t")
	if f[0] != "2" || f[4] != "no" || f[5] != "0" || f[6] != "" || f[8] != "" || f[9] != "" || f[14] != "" || f[16] != "-" {
		t.Errorf("got %q", lines[1])
	}
}

func TestReport_shouldCountTheWholeAttemptAsAGapWithoutTheMonitorsRecord(t *testing.T) {
	// setup: a runs directory from before the monitor.
	runs := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runs, "pair1", "attempt1"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(runs, "pair1", "attempt1"))
	if err != nil {
		t.Fatal(err)
	}
	t0, err := birthTime(st)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(runs, "pairs.log"), time.Unix(t0+200, 0).UTC().Format(time.RFC3339)+" pair 1 attempt 1: faults=[none none ] health=ok\n")

	// exercise
	var out strings.Builder
	err = report(&out, runs)

	// verify
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Split(strings.Split(out.String(), "\n")[1], "\t")
	if f[5] != "0" || f[15] != "200" {
		t.Errorf("got %q", out.String())
	}
}
