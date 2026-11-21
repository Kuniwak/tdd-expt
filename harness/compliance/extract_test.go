package compliance_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func TestClassification(t *testing.T) {
	testCases := map[string]struct {
		path       string
		test, body bool
	}{
		"source":            {path: "src/parser.ts", body: true},
		"spec next to it":   {path: "src/parser.test.ts", test: true},
		"tests directory":   {path: "test/parse.ts", test: true},
		"vitest config":     {path: "vitest.config.ts"},
		"declaration":       {path: "src/types.d.ts"},
		"package manifest":  {path: "package.json"},
		"dependency source": {path: "node_modules/x/index.js"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			test, body := compliance.IsTestFile(tc.path), compliance.IsBodyFile(tc.path)

			// assert
			if test != tc.test || body != tc.body {
				t.Errorf("want (test=%v, body=%v), got (%v, %v)", tc.test, tc.body, test, body)
			}
		})
	}
}

func TestIsTestRun(t *testing.T) {
	testCases := map[string]bool{
		"node --test test/":                        true,
		"npx tsx --test src/*.test.ts":             true,
		"npm test":                                 true,
		"npm run test -- --watch=false":            true,
		"npx vitest run":                           true,
		"tsc --noEmit":                             false,
		"node dist/index.js":                       false,
		"node --experimental-strip-types --test x": true,
	}

	for cmd, want := range testCases {
		t.Run(cmd, func(t *testing.T) {
			// execute
			got := compliance.IsTestRun(cmd)

			// assert
			if got != want {
				t.Errorf("want %v, got %v", want, got)
			}
		})
	}
}

func TestIsGreen(t *testing.T) {
	testCases := map[string]struct {
		call compliance.Call
		want bool
	}{
		"node test passing": {call: compliance.Call{Result: "# tests 3\n# pass 3\n# fail 0"}, want: true},
		"node test failing": {call: compliance.Call{Result: "# tests 3\n# pass 2\n# fail 1"}, want: false},
		"vitest failing":    {call: compliance.Call{Result: "Tests  1 failed | 2 passed (3)"}, want: false},
		"non-zero exit":     {call: compliance.Call{Result: "Error", IsError: true}, want: false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.IsGreen(tc.call)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestTestCases(t *testing.T) {
	// setup
	src := "describe('p', () => {\n  it('parses a name', () => {});\n  test(\"parses a union\", () => {});\n  it.skip(`later`, () => {});\n});"

	// execute
	got := compliance.TestCases("t.ts", src)

	// assert
	want := []string{"t.ts\x00parses a name", "t.ts\x00parses a union", "t.ts\x00later"}
	if !slices.Equal(got, want) {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestImportsTypeScript(t *testing.T) {
	testCases := map[string]struct {
		file, src string
		want      bool
	}{
		"body imports typescript":  {file: "src/index.ts", src: "import ts from 'typescript';", want: true},
		"body requires typescript": {file: "src/a.ts", src: `const ts = require("typescript");`, want: true},
		"only a test imports it":   {file: "src/a.test.ts", src: "import ts from 'typescript';", want: false},
		"no import":                {file: "src/index.ts", src: "export const parse = () => 1;", want: false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			dir := t.TempDir()
			p := filepath.Join(dir, tc.file)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}

			// execute
			got, err := compliance.ImportsTypeScript(dir)

			// assert
			if err != nil || got != tc.want {
				t.Errorf("want (%v, nil), got (%v, %v)", tc.want, got, err)
			}
		})
	}
}
