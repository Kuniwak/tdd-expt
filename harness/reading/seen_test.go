package reading_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/reading"
)

func body(paths ...string) map[string]bool {
	m := map[string]bool{}
	for _, p := range paths {
		m[p] = true
	}
	return m
}

func TestSeen_shouldCountTheLinesOfANewFileAsUnseenUnlessWritten(t *testing.T) {
	s := reading.NewSeen()

	// execute: a.ts appears through a command, b.ts through the agent's write
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 4}}, false)
	s.Apply("b.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 2}}, true)

	// assert
	if seen, lines := s.Count(body("a.ts", "b.ts")); seen != 2 || lines != 6 {
		t.Errorf("want 2 of 6, got %d of %d", seen, lines)
	}
}

func TestSeen_shouldMarkTheRangeOfARead(t *testing.T) {
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 10}}, false)

	// execute: lines 3..5, then a range past the end (lines 9..10 only)
	s.Read("a.ts", 3, 3)
	s.Read("a.ts", 9, 5)

	// assert
	if seen, lines := s.Count(body("a.ts")); seen != 5 || lines != 10 {
		t.Errorf("want 5 of 10, got %d of %d", seen, lines)
	}
}

func TestSeen_shouldReadFromTheFirstLineWithoutAnOffset(t *testing.T) {
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 3}}, false)

	// execute: an offset of 0 is the first line
	s.Read("a.ts", 0, 1)

	// assert
	if seen, _ := s.Count(body("a.ts")); seen != 1 {
		t.Errorf("want line 1 seen, got %d lines", seen)
	}
}

func TestSeen_shouldIgnoreAReadOfAnUnknownFile(t *testing.T) {
	s := reading.NewSeen()

	// execute
	s.Read("none.ts", 1, 10)

	// assert
	if seen, lines := s.Count(body("none.ts")); seen != 0 || lines != 0 {
		t.Errorf("want nothing, got %d of %d", seen, lines)
	}
}

func TestSeen_shouldMoveSeenLinesThroughAChangeAndForgetTheChangedOnes(t *testing.T) {
	// setup: a.ts has lines 1..6, all read
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 6}}, false)
	s.Read("a.ts", 1, 6)

	// execute: a command inserts 2 lines after line 1 and replaces line 4
	// by 3 lines; old lines 2, 3, 5, 6 stay seen
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 1, OldCount: 0, NewStart: 2, NewCount: 2}, {OldStart: 4, OldCount: 1, NewStart: 6, NewCount: 3}}, false)

	// assert: 1 + 2 + 3 + 2 = 9 lines, of which old lines 1, 2, 3, 5, 6
	if seen, lines := s.Count(body("a.ts")); seen != 5 || lines != 10 {
		t.Errorf("want 5 of 10, got %d of %d", seen, lines)
	}
	// the inserted lines are at 2..3: reading line 2..3 adds 2
	s.Read("a.ts", 2, 2)
	if seen, _ := s.Count(body("a.ts")); seen != 7 {
		t.Errorf("want the inserted lines at 2 and 3, got %d seen", seen)
	}
}

func TestSeen_shouldDropADeletedFile(t *testing.T) {
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 3}}, true)

	// execute
	s.Delete("a.ts")

	// assert
	if seen, lines := s.Count(body("a.ts")); seen != 0 || lines != 0 {
		t.Errorf("want nothing, got %d of %d", seen, lines)
	}
}

func TestSeen_shouldMarkAWholeFileAndForgetEverything(t *testing.T) {
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 3}}, false)
	s.Apply("b.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 2}}, false)

	// execute
	s.All("a.ts")
	all, _ := s.Count(body("a.ts", "b.ts"))
	s.Forget()
	none, lines := s.Count(body("a.ts", "b.ts"))

	// assert
	if all != 3 || none != 0 || lines != 5 {
		t.Errorf("want 3 then 0 of 5, got %d, %d of %d", all, none, lines)
	}
}

func TestSeen_shouldCountOnlyTheBodyFiles(t *testing.T) {
	s := reading.NewSeen()
	s.Apply("a.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 3}}, true)
	s.Apply("a.test.ts", []metrics.Hunk{{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 7}}, true)

	// execute
	seen, lines := s.Count(body("a.ts"))

	// assert
	if seen != 3 || lines != 3 {
		t.Errorf("want 3 of 3, got %d of %d", seen, lines)
	}
}
