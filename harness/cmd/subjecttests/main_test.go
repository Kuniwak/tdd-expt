package main

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/replay"
)

func TestStatus_shouldTellAbsentAndUnrunnableTestsFromMeasuredOnes(t *testing.T) {
	cases := []struct {
		files int
		f     replay.Framework
		want  string
	}{
		{0, replay.NoTests, "none"},
		{0, replay.Vitest, "none"}, // a test script without test files
		{2, replay.NoTests, "unrunnable"},
		{2, replay.Unsupported, "coverage-only"},
		{1, replay.NodeTest, "measured"},
		{1, replay.Vitest, "measured"},
	}
	for _, c := range cases {
		if got := status(c.files, c.f); got != c.want {
			t.Errorf("status(%d, %s): want %s, got %s", c.files, c.f, c.want, got)
		}
	}
}

func TestAllPassed(t *testing.T) {
	if allPassed(nil) {
		t.Error("no test case is not all passed")
	}
	if !allPassed([]replay.Event{{Passed: true}, {Passed: true}}) {
		t.Error("want true when every test passed")
	}
	if allPassed([]replay.Event{{Passed: true}, {Passed: false}}) {
		t.Error("want false with a failed test")
	}
}

func TestTally(t *testing.T) {
	p, f := tally([]replay.Event{{Passed: true}, {Passed: false}, {Passed: true}})
	if p != 2 || f != 1 {
		t.Errorf("want 2 passed and 1 failed, got %d and %d", p, f)
	}
}
