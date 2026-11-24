package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// hookFile is a hook-times.tsv that the test appends to.
type hookFile struct {
	out string
	err error
}

func (f *hookFile) read() (string, error) { return f.out, f.err }

func TestHookClock_shouldSumTheHooksAppendedSinceTheLastCall(t *testing.T) {
	// setup: two hooks of 1 and 2 seconds, then one of 4 seconds, and a
	// malformed line
	f := &hookFile{out: "t1\tBash\t0\t1000000000\nt2\tEdit\t5000000000\t7000000000\n"}
	h := &hookClock{read: f.read}

	// execute
	first := h.since()
	f.out += "t3\tBash\t10000000000\t14000000000\nbroken\n"
	second := h.since()
	third := h.since()

	// assert
	if first != 3*time.Second || second != 4*time.Second || third != 0 {
		t.Errorf("want 3s, 4s, and 0s, got %v, %v, and %v", first, second, third)
	}
}

func TestHookClock_shouldCountNothingWhenTheFileCannotBeRead(t *testing.T) {
	// setup
	f := &hookFile{out: "t1\tBash\t0\t1000000000\n"}
	h := &hookClock{read: f.read}
	h.since()
	f.out += "t2\tBash\t0\t2000000000\n"
	f.err = errors.New("no container")

	// execute
	failed := h.since()
	f.err = nil
	after := h.since()

	// assert: the hook appended while the file could not be read is
	// counted once it can
	if failed != 0 || after != 2*time.Second {
		t.Errorf("want 0s and then 2s, got %v and %v", failed, after)
	}
}

func TestHookClock_shouldTellTheHooksOfTheTurnSoFarWithoutAdvancing(t *testing.T) {
	// setup: a hook of the previous turn, then two of this turn
	f := &hookFile{out: "t1\tBash\t0\t1000000000\n"}
	h := &hookClock{read: f.read}
	h.since()
	f.out += "t2\tBash\t0\t2000000000\n"

	// execute: the session reads the hooks in the middle of the turn, and
	// the trial at its end
	middle := h.pending()
	f.out += "t3\tBash\t0\t3000000000\n"
	later := h.pending()
	end := h.since()

	// assert
	if middle != 2*time.Second || later != 5*time.Second || end != 5*time.Second {
		t.Errorf("want 2s, 5s, and 5s, got %v, %v, and %v", middle, later, end)
	}
}

func TestHookClock_shouldLetTheSessionAndTheTrialReadAtOnce(t *testing.T) {
	// setup: the session's clock reads the hooks of the turn so far from a
	// timer's goroutine while the trial reads them at the end of a turn;
	// go test -race finds a data race on what was read
	h := &hookClock{read: func() (string, error) { return "t1\tBash\t0\t1000000000\n", nil }}
	done := make(chan struct{})

	// execute
	go func() {
		defer close(done)
		for range 100 {
			h.pending()
		}
	}()
	for range 100 {
		h.since()
	}
	<-done

	// assert
	if got := h.pending(); got != 0 {
		t.Errorf("want nothing pending after the trial read every hook, got %v", got)
	}
}

// flakyFile is a hook-times.tsv whose reads fail, or hang until released,
// before they succeed.
type flakyFile struct {
	mu      sync.Mutex
	out     string
	fails   int           // reads that fail before one succeeds
	hangs   int           // reads that hang before one succeeds
	release chan struct{} // ends the hanging reads
	reads   int
}

func (f *flakyFile) read() (string, error) {
	f.mu.Lock()
	f.reads++
	n := f.reads
	f.mu.Unlock()
	if n <= f.hangs {
		<-f.release
		return "", errors.New("released")
	}
	if n <= f.fails {
		return "", errors.New("no container")
	}
	return f.out, nil
}

func TestHookClock_shouldReadAgainOnceWhenTheFileCannotBeRead(t *testing.T) {
	// setup
	f := &flakyFile{out: "t1\tBash\t0\t1000000000\n", fails: 1}
	h := &hookClock{read: f.read}

	// execute
	got := h.pending()

	// assert
	if got != time.Second || f.reads != 2 {
		t.Errorf("want 1s after 2 reads, got %v after %d", got, f.reads)
	}
}

func TestHookClock_shouldCountNothingWhenTheSecondReadFailsToo(t *testing.T) {
	// setup
	f := &flakyFile{out: "t1\tBash\t0\t1000000000\n", fails: 2}
	h := &hookClock{read: f.read}

	// execute
	got := h.since()

	// assert: no third read; the hook is counted at the next call
	if got != 0 || f.reads != 2 {
		t.Errorf("want 0s after 2 reads, got %v after %d", got, f.reads)
	}
	if next := h.since(); next != time.Second {
		t.Errorf("want the hook counted at the next call, got %v", next)
	}
}

func TestHookClock_shouldGiveUpAReadThatTakesLongerThanTheTimeout(t *testing.T) {
	// setup: the first read hangs (an unresponsive docker exec)
	f := &flakyFile{out: "t1\tBash\t0\t1000000000\n", hangs: 1, release: make(chan struct{})}
	defer close(f.release)
	h := &hookClock{read: f.read, timeout: 50 * time.Millisecond}

	// execute
	start := time.Now()
	got := h.pending()
	took := time.Since(start)

	// assert
	if got != time.Second || took > 5*time.Second {
		t.Errorf("want 1s from the second read after the timeout, got %v after %v", got, took)
	}
}

func TestHookClock_shouldGiveUpATimedOutReadTwiceAndCountNothing(t *testing.T) {
	// setup
	f := &flakyFile{out: "t1\tBash\t0\t1000000000\n", hangs: 2, release: make(chan struct{})}
	defer close(f.release)
	h := &hookClock{read: f.read, timeout: 50 * time.Millisecond}

	// execute
	got := h.since()

	// assert
	if got != 0 {
		t.Errorf("want 0s, got %v", got)
	}
}

func TestNewHookClock_shouldTimeTheReadsOutAfter10Seconds(t *testing.T) {
	// execute
	h := newHookClock(&env.Trial{})

	// assert
	if h.timeout != 10*time.Second {
		t.Errorf("want a timeout of 10s, got %v", h.timeout)
	}
}
