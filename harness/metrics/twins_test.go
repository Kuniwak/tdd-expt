package metrics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var scored = map[string]string{
	"src/index.ts":       "export const parse = 1;\n",
	"src/index.mjs":      "export const parse = 1;\n",
	"src/own.mjs":        "export const own = 1;\n",
	"src/types.d.ts":     "export type T = 1;\n",
	"src/types.d.mjs":    "export {};\n",
	"test/a.test.ts":     "import { test } from 'node:test';\ntest('a', () => {});\n",
	"test/a.test.mjs":    "import { test } from 'node:test';\ntest('a', () => {});\n",
	"test/own.test.mjs":  "import { test } from 'node:test';\ntest('b', () => {});\n",
	"node_modules/x.ts":  "",
	"node_modules/x.mjs": "",
}

func TestCountTests_shouldLeaveOutTheScorersTwins(t *testing.T) {
	// setup
	dir := writeTree(t, scored)

	// execute
	got, err := metrics.CountTests(dir)

	// assert: a.test.ts and the subject's own own.test.mjs
	if err != nil || got != (metrics.TestUnits{Files: 2, Cases: 2}) {
		t.Errorf("want 2 files and 2 cases, got %+v (%v)", got, err)
	}
}

func TestCopyWithoutTwins_shouldDropOnlyTheScorersTwins(t *testing.T) {
	// setup
	src := writeTree(t, scored)
	dst := filepath.Join(t.TempDir(), "copy")

	// execute
	err := metrics.CopyWithoutTwins(src, dst)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{"src/index.ts": true, "src/index.mjs": false, "src/own.mjs": true, "src/types.d.ts": true,
		"src/types.d.mjs": true, "test/a.test.ts": true, "test/a.test.mjs": false, "test/own.test.mjs": true, "node_modules/x.ts": false} {
		_, err := os.Stat(filepath.Join(dst, rel))
		if (err == nil) != want {
			t.Errorf("%s in the copy: want %v, got %v", rel, want, err == nil)
		}
	}
	if _, err := os.Stat(filepath.Join(src, "src/index.mjs")); err != nil {
		t.Error("the record must stay as it is")
	}
}
