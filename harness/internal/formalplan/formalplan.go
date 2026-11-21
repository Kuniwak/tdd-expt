// Package formalplan reads docs/formal-plan.md so that tests can check the
// harness against the plan's text.
package formalplan

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Read returns the text of the formal plan.
func Read(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("formalplan: cannot locate the source file")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "formal-plan.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Section returns the text from the line that starts with start up to (not
// including) the next line that starts with end.
func Section(t testing.TB, plan, start, end string) string {
	t.Helper()
	i := strings.Index(plan, "\n"+start)
	if i < 0 {
		t.Fatalf("formalplan: heading %q not found", start)
	}
	rest := plan[i+1:]
	j := strings.Index(rest[len(start):], "\n"+end)
	if j < 0 {
		t.Fatalf("formalplan: heading %q not found after %q", end, start)
	}
	return rest[:len(start)+j+1]
}
