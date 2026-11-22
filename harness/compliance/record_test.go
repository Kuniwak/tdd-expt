package compliance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

func TestImportsFramework(t *testing.T) {
	testCases := map[string]bool{
		"import { test } from 'node:test';":            true,
		"import test from \"node:test\"":               true,
		"import { describe, it } from 'vitest'":        true,
		"const { test } = require('node:test')":        true,
		"await import('vitest')":                       true,
		"import 'vitest'":                              true,
		"import { defineConfig } from 'vitest/config'": false,
		"import { parse } from './index.ts'":           false,
		"// mentions vitest in a comment":              false,
	}
	for src, want := range testCases {
		t.Run(src, func(t *testing.T) {
			if got := compliance.ImportsFramework(src); got != want {
				t.Errorf("want %v, got %v", want, got)
			}
		})
	}
}

func TestEvents(t *testing.T) {
	// setup: stage 1 passes at once; stage 2 is sent back with x twice
	// (DR-096: the same counterexample again), then with y; an uncallable
	// counterexample is not an event.
	x := &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}
	x2 := &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}
	y := &protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "y"}
	u := &protocol.Counterexample{Outcome: protocol.Uncallable}
	turns := []compliance.Turn{
		{Stage: 1}, {Stage: 2, CE: x}, {Stage: 2, CE: x2}, {Stage: 2, CE: u}, {Stage: 2, CE: y}, {Stage: 2}, {Stage: 3},
	}

	// execute
	events := compliance.Events(turns)

	// assert
	want := []compliance.Event{{Turn: 0, Stage: 1}, {Turn: 1, Stage: 2}, {Turn: 2, Stage: 2, CE: x}, {Turn: 5, Stage: 2, CE: y}, {Turn: 6, Stage: 3}}
	if len(events) != len(want) {
		t.Fatalf("want %d events, got %+v", len(want), events)
	}
	for i := range want {
		e, w := events[i], want[i]
		if e.Turn != w.Turn || e.Stage != w.Stage || (e.CE == nil) != (w.CE == nil) || e.CE != nil && *e.CE != *w.CE {
			t.Errorf("event %d: want %+v, got %+v", i, w, e)
		}
	}
}

func TestSnapshots_TestChange(t *testing.T) {
	// setup: a repository with three commits: a test file, a body file, and
	// deleting the test file.
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(p, s string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("test/a.test.ts", "import { test } from 'node:test';\n")
	git("add", "-A")
	git("commit", "-q", "-m", "t1 Write")
	write("src/index.ts", "export const parse = (s: string) => s;\n")
	git("add", "-A")
	git("commit", "-q", "-m", "t2 Write")
	git("rm", "-q", "test/a.test.ts")
	git("commit", "-q", "-m", "t3 Bash")
	s := compliance.Snapshots{GitDir: filepath.Join(dir, ".git")}
	snaps, err := s.Ordered([]compliance.Turn{{ToolCalls: map[string]bool{"t1": true}}, {ToolCalls: map[string]bool{"t2": true, "t3": true}}})
	if err != nil || len(snaps) != 3 || snaps[0].Turn != 0 || snaps[2].Turn != 1 {
		t.Fatalf("ordered: %+v %v", snaps, err)
	}

	// execute and assert
	for i, want := range []bool{true, false, true} {
		got, err := s.TestChange(snaps[i].Commit)
		if err != nil || got != want {
			t.Errorf("snapshot %d: want %v, got %v (%v)", i, want, got, err)
		}
	}
}

func TestSnapshots_TestChange_shouldCountTestFilesWithVitestGlobals(t *testing.T) {
	// setup: vitest with globals: true lets tests use describe/it without
	// importing vitest; such files are named by vitest's default include
	// pattern (assumption G32).
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(p, s string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("vitest.config.ts", "import { defineConfig } from 'vitest/config';\nexport default defineConfig({ test: { globals: true } });\n")
	git("add", "-A")
	git("commit", "-q", "-m", "t1 Write")
	write("src/parse.spec.ts", "describe('parse', () => { it('reads a name', () => {}); });\n")
	git("add", "-A")
	git("commit", "-q", "-m", "t2 Write")
	write("src/helper.ts", "export const x = 1;\n")
	git("add", "-A")
	git("commit", "-q", "-m", "t3 Write")
	s := compliance.Snapshots{GitDir: filepath.Join(dir, ".git")}
	head := func(n int) string {
		out, err := exec.Command("git", "--git-dir", s.GitDir, "rev-parse", "HEAD~"+strconv.Itoa(n)).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}

	// execute
	spec, err1 := s.TestChange(head(1))
	helper, err2 := s.TestChange(head(0))

	// assert
	if err1 != nil || err2 != nil || !spec || helper {
		t.Errorf("want the spec file a test change and the helper not, got %v %v (%v %v)", spec, helper, err1, err2)
	}
}

func TestSnapshots_TestChange_shouldNotCountSpecFilesWithoutVitestGlobals(t *testing.T) {
	// setup
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	_ = os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "src", "parse.spec.ts"), []byte("export const notATest = 1;\n"), 0o644)
	run("init", "-q")
	run("add", "-A")
	run("commit", "-q", "-m", "t1 Write")
	s := compliance.Snapshots{GitDir: filepath.Join(dir, ".git")}
	out, _ := exec.Command("git", "--git-dir", s.GitDir, "rev-parse", "HEAD").Output()

	// execute
	got, err := s.TestChange(strings.TrimSpace(string(out)))

	// assert
	if err != nil || got {
		t.Errorf("want no test change, got %v (%v)", got, err)
	}
}

func TestIsTestFile_shouldFollowTheImportAndTheGlobalsRules(t *testing.T) {
	cases := []struct {
		path, source  string
		globals, want bool
	}{
		{"test/a.test.ts", "import { test } from 'node:test'", false, true},
		{"src/a.ts", "import { it } from 'vitest'", false, true},
		{"src/a.test.ts", "it('x', () => {})", false, false},
		{"src/a.test.ts", "it('x', () => {})", true, true},
		{"node_modules/x/a.test.ts", "import 'vitest'", true, false},
		{"README.md", "import 'vitest'", false, false},
	}
	for _, c := range cases {
		if got := compliance.IsTestFile(c.path, c.source, c.globals); got != c.want {
			t.Errorf("%s globals=%v: want %v, got %v", c.path, c.globals, c.want, got)
		}
	}
}

func TestGlobalsOn_shouldNeedAConfigurationFileWithGlobals(t *testing.T) {
	if !compliance.GlobalsOn("vitest.config.ts", []byte("test: { globals: true }")) ||
		compliance.GlobalsOn("vitest.config.ts", []byte("test: {}")) ||
		compliance.GlobalsOn("other.config.ts", []byte("globals: true")) {
		t.Error("want only a vitest or vite configuration with globals: true")
	}
}
