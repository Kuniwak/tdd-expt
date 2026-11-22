package compliance_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func TestImportsTypeScript(t *testing.T) {
	testCases := map[string]struct {
		file, src string
		want      bool
	}{
		"body imports typescript":  {file: "src/index.ts", src: "import ts from 'typescript';", want: true},
		"body requires typescript": {file: "src/a.ts", src: `const ts = require("typescript");`, want: true},
		"only a test imports it":   {file: "test/a.test.ts", src: "import ts from 'typescript';", want: false},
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
			got, err := compliance.ImportsTypeScript(dir, map[string]bool{"test/a.test.ts": true})

			// assert
			if err != nil || got != tc.want {
				t.Errorf("want (%v, nil), got (%v, %v)", tc.want, got, err)
			}
		})
	}
}
