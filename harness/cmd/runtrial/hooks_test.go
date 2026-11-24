package main

import (
	"errors"
	"testing"
	"time"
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
