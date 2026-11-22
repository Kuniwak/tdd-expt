package replay_test

import (
	"testing"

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
