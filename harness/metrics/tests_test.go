package metrics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

func TestCountTestCalls_shouldCountSuitesAndCasesButNotSubtestsOrMethods(t *testing.T) {
	// setup
	src := "describe('a', () => {\n  it('x', () => {});\n  it.skip('y', () => {});\n  test.each([1, 2])('z %d', () => {});\n});\n" +
		"suite('b', () => { test('w', async (t) => { await t.test('sub', () => {}); }); });\n" +
		"describe.only('c', () => {});\nfoo.describe('d'); visit('e'); const it2 = 1;\n"

	// execute
	suites, cases := metrics.CountTestCalls(src)

	// assert
	if suites != 3 || cases != 4 {
		t.Errorf("want 3 suites (a, b, c) and 4 cases (x, y, z, w), got %d and %d", suites, cases)
	}
}

func TestCountTests_shouldCountTheTestFilesOfDR098AndG32(t *testing.T) {
	// setup: one node:test file, one vitest globals file, one body file, and
	// a test file under node_modules
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("test/parse.test.ts", "import { test } from 'node:test';\ntest('a', () => {});\ntest('b', () => {});\n")
	write("src/lex.spec.ts", "describe('lex', () => { it('c', () => {}); });\n")
	write("src/index.ts", "export function parse() { return test(); }\n")
	write("node_modules/x/y.test.ts", "import { it } from 'vitest'; it('d', () => {});\n")
	write("vitest.config.ts", "export default { test: { globals: true } };\n")

	// execute
	got, err := metrics.CountTests(dir)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got != (metrics.TestUnits{Files: 2, Suites: 1, Cases: 3}) {
		t.Errorf("want 2 files, 1 suite, 3 cases, got %+v", got)
	}
	files, err := metrics.TestFiles(dir)
	if err != nil || len(files) != 2 || files[0] != "src/lex.spec.ts" || files[1] != "test/parse.test.ts" {
		t.Errorf("want the two test files, got %v (%v)", files, err)
	}
}
