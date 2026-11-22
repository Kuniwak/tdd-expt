// Package hostmon reads the records of scripts/hostmon.sh and summarizes the
// memory of the host over each attempt of a pair (assumptions-goal2.md G45).
// It reads no group label: the attempts come from pairs.log and the attempt
// directories' times.
package hostmon

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sample is a row of mem.tsv, with the columns the report uses.
type Sample struct {
	Epoch      int64
	Pressure   int // kern.memorystatus_vm_pressure_level: 1 normal, 2 warn, 4 critical
	SwapUsedMB float64
	Swapins    int64 // pages, cumulative
	VMPID      string
	RootFreeKB int64
	// HasRootFree is false on the rows without the 60-second values.
	HasRootFree bool
	// DockerMemMiB is the memory of the running containers; HasDockerMem is
	// false when docker stats could not be read.
	DockerMemMiB float64
	HasDockerMem bool
	// VMMemTotalMiB is the memory of Docker's virtual machine (docker info's
	// MemTotal); HasVMMemTotal is false when it could not be read.
	VMMemTotalMiB float64
	HasVMMemTotal bool
}

// Event is a row of oom.tsv.
type Event struct {
	Epoch  int64
	Action string // oom or die
}

// Logged is the end of an attempt: the time of its line in pairs.log.
type Logged struct {
	Key
	End int64
}

// readTSV calls row with the fields of each row after the header, by the
// header's names. It skips a row with fewer columns than the header, which a
// stop of the writer can leave.
func readTSV(r io.Reader, first string, row func(f map[string]string) error) error {
	s := bufio.NewScanner(r)
	if !s.Scan() || !strings.HasPrefix(s.Text(), first+"\t") {
		return fmt.Errorf("hostmon: no header starting with %q", first)
	}
	names := strings.Split(s.Text(), "\t")
	for n := 2; s.Scan(); n++ {
		v := strings.Split(s.Text(), "\t")
		if len(v) < len(names) {
			continue
		}
		f := make(map[string]string, len(names))
		for i, name := range names {
			f[name] = v[i]
		}
		if err := row(f); err != nil {
			return fmt.Errorf("hostmon: line %d: %w", n, err)
		}
	}
	return s.Err()
}

// ParseMem reads mem.tsv.
func ParseMem(r io.Reader) ([]Sample, error) {
	var out []Sample
	err := readTSV(r, "epoch", func(f map[string]string) error {
		var s Sample
		var err error
		if s.Epoch, err = strconv.ParseInt(f["epoch"], 10, 64); err != nil {
			return err
		}
		if s.Pressure, err = strconv.Atoi(f["pressure_level"]); err != nil {
			return err
		}
		if s.SwapUsedMB, err = strconv.ParseFloat(f["swap_used_mb"], 64); err != nil {
			return err
		}
		if s.Swapins, err = strconv.ParseInt(f["swapins"], 10, 64); err != nil {
			return err
		}
		s.VMPID = f["vm_pid"]
		if v := f["root_free_kb"]; v != "" {
			if s.RootFreeKB, err = strconv.ParseInt(v, 10, 64); err != nil {
				return err
			}
			s.HasRootFree = true
		}
		if s.DockerMemMiB, s.HasDockerMem, err = optionalFloat(f["docker_mem_mib"]); err != nil {
			return err
		}
		if s.VMMemTotalMiB, s.HasVMMemTotal, err = optionalFloat(f["vm_mem_total_mib"]); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

// optionalFloat parses a value that may be empty (or absent from an older
// header); ok is false then.
func optionalFloat(v string) (x float64, ok bool, err error) {
	if v == "" {
		return 0, false, nil
	}
	x, err = strconv.ParseFloat(v, 64)
	return x, err == nil, err
}

// ParseEvents reads oom.tsv.
func ParseEvents(r io.Reader) ([]Event, error) {
	var out []Event
	err := readTSV(r, "epoch", func(f map[string]string) error {
		e, err := strconv.ParseInt(f["epoch"], 10, 64)
		if err != nil {
			return err
		}
		out = append(out, Event{Epoch: e, Action: f["event"]})
		return nil
	})
	return out, err
}

// logLine matches the start of an attempt's line in pairs.log. The rest of
// the line is not read; the early shakedown's lines carry the group labels
// after the attempt.
var logLine = regexp.MustCompile(`^(\S+) pair (\d+) (?:type \S+ )?attempt (\d+):`)

// ParsePairsLog reads the end of each attempt from pairs.log.
func ParsePairsLog(r io.Reader) ([]Logged, error) {
	var out []Logged
	s := bufio.NewScanner(r)
	for s.Scan() {
		m := logLine.FindStringSubmatch(s.Text())
		if m == nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, m[1])
		if err != nil {
			return nil, fmt.Errorf("hostmon: pairs.log: %w", err)
		}
		p, _ := strconv.Atoi(m[2])
		a, _ := strconv.Atoi(m[3])
		out = append(out, Logged{Key: Key{Pair: p, Attempt: a}, End: t.Unix()})
	}
	return out, s.Err()
}
