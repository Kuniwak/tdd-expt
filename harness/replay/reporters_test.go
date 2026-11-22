package replay_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/replay"
)

// The reporters' validation (DR-090, in place of agreement with an LLM):
// fixtures with known test cases and results are replayed, and the observed
// test cases must equal the known ones.
func TestReporters_shouldRecordKnownTests(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts containers")
	}
	// setup
	tr, err := env.Up(env.LocalDocker, []string{"api.anthropic.com"}, []string{"registry.npmjs.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Down()
	reporters, _ := filepath.Abs("reporters")
	r := replay.Runner{Trial: tr, ReportersDir: reporters, Timeout: 120 * time.Second}
	if err := r.Prepare(); err != nil {
		t.Fatal(err)
	}
	testCases := map[string]struct {
		fixture   string
		framework replay.Framework
		want      map[string]bool
	}{
		"node:test": {fixture: "nodetest", framework: replay.NodeTest, want: map[string]bool{
			"test/parse.test.ts\x00accepts a name": true, "test/parse.test.ts\x00fails on purpose": false,
			"test/parse.test.ts\x00nested > rejects bad": true, "test/parse.test.ts\x00accepts x": true, "test/parse.test.ts\x00accepts y": true,
		}},
		"vitest": {fixture: "vitest", framework: replay.Vitest, want: map[string]bool{
			"test/parse.test.ts\x00accepts a name": true, "test/parse.test.ts\x00fails on purpose": false,
			"test/parse.test.ts\x00nested > rejects bad": true, "test/parse.test.ts\x00accepts x": true, "test/parse.test.ts\x00accepts y": true,
			"src/index.ts\x00in-source test": true,
		}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			o, err := r.Observe(filepath.Join("testdata", tc.fixture))

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if o.Framework != tc.framework || !o.Consistent {
				t.Fatalf("want a consistent %v run, got %+v", tc.framework, o)
			}
			if len(o.Tests) != len(tc.want) {
				t.Errorf("want %d test cases, got %d: %q", len(tc.want), len(o.Tests), fmt.Sprint(o.Tests))
			}
			for k, v := range tc.want {
				if got, ok := o.Tests[k]; !ok || got != v {
					t.Errorf("test %q: want passed=%v, got %v (present %v); all: %v", k, v, got, ok, o.Tests)
				}
			}
		})
	}
}

func TestRun_shouldSelectTestCasesByName(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts containers")
	}
	// setup
	tr, err := env.Up(env.LocalDocker, []string{"api.anthropic.com"}, []string{"registry.npmjs.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Down()
	reporters, _ := filepath.Abs("reporters")
	r := replay.Runner{Trial: tr, ReportersDir: reporters, Timeout: 120 * time.Second}
	if err := r.Prepare(); err != nil {
		t.Fatal(err)
	}
	testCases := map[string]struct {
		fixture   string
		framework replay.Framework
	}{
		"node:test": {fixture: "nodetest", framework: replay.NodeTest},
		"vitest":    {fixture: "vitest", framework: replay.Vitest},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			if err := r.Load(filepath.Join("testdata", tc.fixture)); err != nil {
				t.Fatal(err)
			}
			for _, leaf := range []string{"accepts x", "rejects bad"} {
				// execute
				events, ok := r.Run(tc.framework, replay.NameFilter(leaf), nil)

				// assert
				if !ok || len(events) != 1 || !strings.HasSuffix(events[0].Name, leaf) || !events[0].Passed {
					t.Errorf("filter %q: want one passing event, got %+v (ok %v)", leaf, events, ok)
				}
			}
		})
	}
}
