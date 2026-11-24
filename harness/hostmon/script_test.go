package hostmon_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/hostmon"
)

// memHeader is the header of mem.tsv that scripts/hostmon.sh writes.
const memHeader = "epoch\tpressure_level\tmemorystatus_level\tswap_used_mb\tswap_total_mb\tcompressor_pages\tswapins\tswapouts\tpageouts\tvm_pid\tvm_rss_kb\tjava\truby\tnode\tvm_footprint_kb\tdocker_mem_mib\troot_free_kb\tvm_mem_total_mib"

// fastColumns are the columns of mem.tsv that every row has; vm_pid and
// vm_rss_kb are empty while Docker's virtual machine is not running.
var fastColumns = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 11, 12, 13}

func skipUnlessIntegration(t *testing.T) {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("runs scripts/hostmon.sh on the host")
	}
}

// startMonitor starts scripts/hostmon.sh with a 2-second interval and the
// slow values every third row.
func startMonitor(t *testing.T, out string, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("bash", "../scripts/hostmon.sh", out)
	cmd.Env = append(append(os.Environ(), "HOSTMON_INTERVAL=2", "HOSTMON_SLOW_EVERY=3"), env...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// exitLimit is how long the monitor may take to end after SIGTERM: bash runs
// the trap after the command in progress, and docker stats may take up to
// its bound of 30 seconds on a loaded host.
const exitLimit = 45 * time.Second

// waitExit waits for the monitor to end within the limit.
func waitExit(t *testing.T, cmd *exec.Cmd, limit time.Duration) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(limit):
		_ = cmd.Process.Kill()
		t.Fatalf("hostmon.sh did not end within %v", limit)
	}
}

// waitRows waits until the file has at least n rows after its header.
func waitRows(t *testing.T, path string, n int, limit time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil && strings.Count(string(b), "\n") > n {
			return
		}
	}
	t.Fatalf("%s did not get %d rows within %v", path, n, limit)
}

// children returns the process IDs of the children of the process, its
// docker events among them, and none of the other processes of the host.
func children(t *testing.T, pid int) []int {
	t.Helper()
	out, _ := exec.Command("pgrep", "-P", strconv.Itoa(pid)).Output()
	var ids []int
	for _, f := range strings.Fields(string(out)) {
		if id, err := strconv.Atoi(f); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// waitGone waits until none of the processes is running.
func waitGone(t *testing.T, ids []int, limit time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(limit); ; time.Sleep(200 * time.Millisecond) {
		var left []int
		for _, id := range ids {
			if syscall.Kill(id, 0) == nil {
				left = append(left, id)
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("children of the monitor left running: %v", left)
		}
	}
}

func TestHostmonScript_shouldWriteTheRowsOfMemTSVAndStopOnSIGTERM(t *testing.T) {
	// setup
	skipUnlessIntegration(t)
	out := filepath.Join(t.TempDir(), "hostmon")
	cmd := startMonitor(t, out)

	// exercise: wait for five rows rather than a fixed time, since a loaded
	// host makes the slow rows overrun the interval.
	waitRows(t, filepath.Join(out, "mem.tsv"), 5, 120*time.Second)
	kids := children(t, cmd.Process.Pid)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitExit(t, cmd, exitLimit)

	// verify: the header, at least five rows of 18 columns with increasing
	// epochs, the fast values on every row and the slow values on some.
	b, err := os.ReadFile(filepath.Join(out, "mem.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if lines[0] != memHeader {
		t.Fatalf("header = %q", lines[0])
	}
	rows := lines[1:]
	if len(rows) < 5 {
		t.Fatalf("got %d rows, want at least 5:\n%s", len(rows), b)
	}
	prev, slow := int64(0), 0
	for _, r := range rows {
		f := strings.Split(r, "\t")
		if len(f) != 18 {
			t.Fatalf("row has %d columns: %q", len(f), r)
		}
		for _, c := range fastColumns {
			if _, err := strconv.ParseFloat(f[c], 64); err != nil {
				t.Errorf("column %d of %q is not a number", c, r)
			}
		}
		epoch, _ := strconv.ParseInt(f[0], 10, 64)
		if epoch <= prev {
			t.Errorf("epoch %d does not increase", epoch)
		}
		prev = epoch
		if f[17] != "" {
			if _, err := strconv.ParseFloat(f[17], 64); err != nil {
				t.Errorf("vm_mem_total_mib of %q is not a number", r)
			}
		}
		if f[16] != "" {
			slow++
			if f[9] != "" && f[14] == "" {
				t.Errorf("the virtual machine %s runs but its footprint is empty: %q", f[9], r)
			}
			if _, err := strconv.ParseInt(f[16], 10, 64); err != nil {
				t.Errorf("root_free_kb of %q is not a number", r)
			}
		}
	}
	if slow == 0 || slow == len(rows) {
		t.Errorf("rows with the slow values = %d of %d, want some but not all", slow, len(rows))
	}
	if got, err := hostmon.ParseMem(strings.NewReader(string(b))); err != nil || len(got) != len(rows) {
		t.Errorf("ParseMem read %d of %d rows: %v", len(got), len(rows), err)
	}
	ev, err := os.ReadFile(filepath.Join(out, "oom.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(ev), "epoch\tevent\texit_code\n") {
		t.Errorf("oom.tsv = %q", ev)
	}
	if len(kids) == 0 {
		t.Error("want the monitor to have its docker events as a child")
	}
	waitGone(t, kids, 15*time.Second)
}

func TestHostmonScript_shouldEndWhenTheParentEnds(t *testing.T) {
	// setup
	skipUnlessIntegration(t)
	parent := exec.Command("sleep", "3")
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = parent.Wait() }()
	cmd := startMonitor(t, filepath.Join(t.TempDir(), "hostmon"), "HOSTMON_PARENT="+strconv.Itoa(parent.Process.Pid))

	// exercise, verify
	waitExit(t, cmd, exitLimit)
}

func TestHostmonScript_shouldAppendToTheRecordOfAnEarlierRun(t *testing.T) {
	// setup
	skipUnlessIntegration(t)
	out := filepath.Join(t.TempDir(), "hostmon")
	for run := range 2 {
		cmd := startMonitor(t, out)
		waitRows(t, filepath.Join(out, "mem.tsv"), run+1, 120*time.Second)
		_ = cmd.Process.Signal(syscall.SIGTERM)
		waitExit(t, cmd, exitLimit)
	}

	// verify: one header and the rows of both runs.
	b, err := os.ReadFile(filepath.Join(out, "mem.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "epoch\t"); n != 1 {
		t.Errorf("mem.tsv has %d headers", n)
	}
	if n := strings.Count(string(b), "\n"); n < 3 {
		t.Errorf("mem.tsv has %d lines, want the rows of both runs", n)
	}
}

func TestPairsScript_shouldRunTheMonitorAndStopItAtTheEnd(t *testing.T) {
	// setup: no pair to run (pair 1 is already accepted), so no trial
	// starts; the monitor runs on a stand-in docker, kept ahead of Docker's
	// on the PATH.
	skipUnlessIntegration(t)
	runs := filepath.Join(t.TempDir(), "pilot")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "done.txt"), []byte("1 a attempt1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := stubDocker(t, "8319705088")

	// exercise
	cmd := exec.Command("bash", "../scripts/pairs.sh", "pilot", "1", "1", runs, "/dev/null")
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "PAIRS_KEEP_PATH=1")
	cmd.Stderr = os.Stderr
	err := cmd.Run()

	// verify: the exit code is unchanged, the monitor was started with its
	// error log in runs/hostmon (it may be stopped before it writes mem.tsv,
	// since no pair runs) and ended with the script.
	if err != nil {
		t.Fatalf("pairs.sh: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runs, "hostmon", "hostmon.err")); err != nil {
		t.Fatal(err)
	}
	// pairs.sh waits for the monitor; a subshell of the monitor, which has
	// its command line, may still be ending.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		out, _ := exec.Command("pgrep", "-f", "hostmon.sh "+runs).Output()
		if len(out) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hostmon.sh left running: %d processes", len(strings.Fields(string(out))))
		}
	}
}

func TestHostmonScript_shouldNotRepeatAnEpochAfterARowSlowerThanTheInterval(t *testing.T) {
	// setup: a docker whose stats take longer than the 1-second interval, and
	// the slow values on every row, so that every row overruns the interval.
	skipUnlessIntegration(t)
	bin := t.TempDir()
	stub := "#!/bin/sh\ncase \"$1\" in stats) sleep 2 ;; events) exec sleep 600 ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "hostmon")
	cmd := startMonitor(t, out, "PATH="+bin+":"+os.Getenv("PATH"), "HOSTMON_INTERVAL=1", "HOSTMON_SLOW_EVERY=1")

	// exercise
	waitRows(t, filepath.Join(out, "mem.tsv"), 3, 120*time.Second)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitExit(t, cmd, exitLimit)

	// verify
	b, err := os.ReadFile(filepath.Join(out, "mem.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")[1:]
	if len(rows) < 3 {
		t.Fatalf("got %d rows, want at least 3:\n%s", len(rows), b)
	}
	prev := int64(0)
	for _, r := range rows {
		epoch, _ := strconv.ParseInt(strings.SplitN(r, "\t", 2)[0], 10, 64)
		if epoch <= prev {
			t.Errorf("epoch %d does not increase:\n%s", epoch, b)
		}
		prev = epoch
	}
}

// stubDocker makes a directory with a docker whose info prints the line (or
// fails when it is empty) and whose stats print two containers' memory.
func stubDocker(t *testing.T, info string) string {
	t.Helper()
	bin := t.TempDir()
	infoCase := "exit 1"
	if info != "" {
		infoCase = "echo " + info
	}
	stub := "#!/bin/sh\ncase \"$1\" in info) " + infoCase + " ;; stats) printf '100MiB / 7.75GiB\\n1.5GiB / 7.75GiB\\n' ;; events) exec sleep 600 ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// monitorRows runs the monitor with the docker of bin until it writes n rows
// and returns the fields of the rows.
func monitorRows(t *testing.T, bin string, n int) [][]string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "hostmon")
	cmd := startMonitor(t, out, "PATH="+bin+":"+os.Getenv("PATH"), "HOSTMON_INTERVAL=1")
	waitRows(t, filepath.Join(out, "mem.tsv"), n, 120*time.Second)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitExit(t, cmd, exitLimit)
	b, err := os.ReadFile(filepath.Join(out, "mem.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, r := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")[1:] {
		rows = append(rows, strings.Split(r, "\t"))
	}
	return rows
}

func TestHostmonScript_shouldRecordTheContainersMemoryOnEveryRowAndTheVirtualMachinesAllocation(t *testing.T) {
	// setup: MemTotal of the Docker of the experiment; the slow values are on
	// every third row.
	skipUnlessIntegration(t)
	bin := stubDocker(t, "8319705088")

	// exercise
	rows := monitorRows(t, bin, 4)

	// verify: 100 MiB + 1.5 GiB on every row, 8319705088 bytes in MiB on
	// every row, and / only on some.
	slow := 0
	for _, f := range rows {
		if len(f) != 18 {
			t.Fatalf("row has %d columns: %q", len(f), f)
		}
		if f[15] != "1636.0" || f[17] != "7934.3" {
			t.Errorf("docker_mem_mib = %q, vm_mem_total_mib = %q; want 1636.0 and 7934.3", f[15], f[17])
		}
		if f[16] != "" {
			slow++
		}
	}
	if slow == 0 || slow == len(rows) {
		t.Errorf("rows with the free space of / = %d of %d, want some but not all", slow, len(rows))
	}
}

func TestHostmonScript_shouldLeaveTheAllocationEmptyWhenDockerInfoFails(t *testing.T) {
	// setup
	skipUnlessIntegration(t)
	bin := stubDocker(t, "")

	// exercise
	rows := monitorRows(t, bin, 2)

	// verify
	for _, f := range rows {
		if len(f) != 18 || f[17] != "" || f[15] != "1636.0" {
			t.Errorf("got %q, want 18 columns, docker_mem_mib 1636.0 and an empty vm_mem_total_mib", f)
		}
	}
}
