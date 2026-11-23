package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
)

func lines(r io.Reader, each func([]byte) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		if err := each(sc.Bytes()); err != nil {
			return err
		}
	}
	return sc.Err()
}

// deniedFetches counts the npm fetches the proxy denied (npm-proxy.log).
func deniedFetches(r io.Reader) (int, error) {
	n := 0
	err := lines(r, func(b []byte) error {
		var e struct{ Msg string }
		if err := json.Unmarshal(b, &e); err != nil {
			return err
		}
		if e.Msg == "denied" {
			n++
		}
		return nil
	})
	return n, err
}

// hookDurations returns the time of each snapshot hook (harness/hook-times.tsv).
func hookDurations(r io.Reader) ([]time.Duration, error) {
	var out []time.Duration
	err := lines(r, func(b []byte) error {
		f := strings.Split(string(b), "\t")
		if len(f) != 4 {
			return fmt.Errorf("hook times: %q has %d fields", b, len(f))
		}
		start, err1 := strconv.ParseInt(f[2], 10, 64)
		end, err2 := strconv.ParseInt(f[3], 10, 64)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("hook times: %q", b)
		}
		out = append(out, time.Duration(end-start))
		return nil
	})
	return out, err
}

// turnStats is what observe reads from the turns of a trial (turns.jsonl).
type turnStats struct {
	// interventions counts the 60-second interventions, and limits the
	// turns the usage limit stopped; unknownResets counts those without
	// the reset time (session.Turn.ResetUnknown), and resumes the turns
	// sent with protocol.Resume after a usage limit (G127).
	interventions, limits, unknownResets, resumes int
	// turns counts the turns, and wall sums their wall-clock time; retries
	// holds the time of Claude Code's API retries (session.Turn.RetryWait)
	// of each turn that had any (G115).
	turns   int
	wall    time.Duration
	retries []time.Duration
}

// turnCounts reads the turns of a trial (turns.jsonl).
func turnCounts(r io.Reader) (turnStats, error) {
	var s turnStats
	err := lines(r, func(b []byte) error {
		var e struct {
			Message     string
			Interrupted bool
			Turn        struct {
				LimitedUntil    *time.Time
				ResetUnknown    bool
				Wall, RetryWait time.Duration
			}
		}
		if err := json.Unmarshal(b, &e); err != nil {
			return err
		}
		if e.Interrupted {
			s.interventions++
		}
		if e.Turn.LimitedUntil != nil {
			s.limits++
		}
		if e.Turn.ResetUnknown {
			s.unknownResets++
		}
		if e.Message == protocol.Resume {
			s.resumes++
		}
		s.turns++
		s.wall += e.Turn.Wall
		if e.Turn.RetryWait > 0 {
			s.retries = append(s.retries, e.Turn.RetryWait)
		}
		return nil
	})
	return s, err
}

// parseDurations returns the time of each call of parse that answered
// (scoring/*/score.json).
func parseDurations(r io.Reader) ([]time.Duration, error) {
	var s struct {
		Records []struct{ Result scorer.Result }
	}
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return nil, err
	}
	var out []time.Duration
	for _, rec := range s.Records {
		if o := rec.Result.Outcome; o == scorer.Accepted || o == scorer.Rejected {
			out = append(out, rec.Result.Duration)
		}
	}
	return out, nil
}

// peakUsage returns the largest size and inode count of the work directory
// (usage.jsonl).
func peakUsage(r io.Reader) (kb, inodes int64, err error) {
	err = lines(r, func(b []byte) error {
		var e struct {
			WorkKB     string `json:"work_kb"`
			WorkInodes string `json:"work_inodes"`
		}
		if err := json.Unmarshal(b, &e); err != nil {
			return err
		}
		k, err1 := strconv.ParseInt(e.WorkKB, 10, 64)
		n, err2 := strconv.ParseInt(e.WorkInodes, 10, 64)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("usage: %q", b)
		}
		kb, inodes = max(kb, k), max(inodes, n)
		return nil
	})
	return kb, inodes, err
}
