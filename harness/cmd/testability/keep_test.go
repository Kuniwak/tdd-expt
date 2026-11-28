package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepWritten_shouldKeepTheWrittenTestsInTheRecordWithoutNodeModules(t *testing.T) {
	// setup: the tree the fixed agent wrote, with an installed framework
	written := t.TempDir()
	for name, body := range map[string]string{
		"package.json":             `{"scripts":{"test":"vitest run"}}`,
		"test/parse.test.ts":       "test('a', () => {})",
		"node_modules/vitest/x.js": "installed",
	} {
		p := filepath.Join(written, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(t.TempDir(), "testability", "19")

	// execute
	err := keepWritten(written, keep)

	// assert: the tests are kept under keep/written, the framework is not
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(keep, "written", "test", "parse.test.ts")); err != nil || string(b) != "test('a', () => {})" {
		t.Errorf("want the test kept, got %q (%v)", b, err)
	}
	if _, err := os.Stat(filepath.Join(keep, "written", "node_modules")); !os.IsNotExist(err) {
		t.Errorf("want node_modules left out, got %v", err)
	}
}
