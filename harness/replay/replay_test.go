package replay_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/replay"
)

func TestDetect(t *testing.T) {
	testCases := map[string]replay.Framework{
		"vitest run":                      replay.Vitest,
		`node --test "test/**/*.test.ts"`: replay.NodeTest,
		"node --test test/":               replay.NodeTest,
		"":                                replay.NoTests,
		`echo "Error: no test specified" && exit 1`: replay.NoTests,
		"jest":                 replay.Unsupported,
		"tsx scripts/check.ts": replay.Unsupported,
	}

	for script, want := range testCases {
		t.Run(script, func(t *testing.T) {
			// execute
			got := replay.Detect(script)

			// assert
			if got != want {
				t.Errorf("want %v, got %v", want, got)
			}
		})
	}
}

func obs(changed []string, testFiles []string, tests map[string]bool) replay.Observation {
	return replay.Observation{Framework: replay.NodeTest, Consistent: true, Changed: changed, TestFiles: testFiles, Tests: tests}
}

func TestEvents_shouldObserveTestFirst(t *testing.T) {
	// setup: a test is written and fails, then the body makes it pass.
	observations := []replay.Observation{
		obs([]string{"test/p.test.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00a": false}),
		obs([]string{"src/index.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00a": true}),
	}

	// execute
	got := compliance.TestFirstRate(compliance.Episodes(replay.Events(observations)))

	// assert
	if got != 1 {
		t.Errorf("want 1, got %v", got)
	}
}

func TestEvents_shouldCountAssertionsAddedToAnExistingTestAsATestChange(t *testing.T) {
	// setup: green; then a single long test grows (same set of test cases),
	// the body changes, and the test passes again.
	observations := []replay.Observation{
		obs([]string{"test/p.test.ts", "src/index.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00all": true}),
		obs([]string{"test/p.test.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00all": false}),
		obs([]string{"src/index.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00all": true}),
	}

	// execute
	events := replay.Events(observations)

	// assert
	tests := 0
	for _, e := range events {
		if e.Kind == compliance.TestChange {
			tests++
		}
	}
	if tests != 2 {
		t.Errorf("want 2 test changes (the first write and the grown test), got %d in %+v", tests, events)
	}
}

func TestEvents_shouldSkipRunsOfInconsistentSnapshots(t *testing.T) {
	// setup
	o := obs([]string{"src/index.ts"}, []string{"test/p.test.ts"}, map[string]bool{"t\x00a": true})
	o.Consistent = false

	// execute
	events := replay.Events([]replay.Observation{o})

	// assert
	for _, e := range events {
		if e.Kind == compliance.Run {
			t.Errorf("want no run event for an inconsistent snapshot, got %+v", events)
		}
	}
}
