package compliance_test

import (
	"os"
	"os/exec"
	"path/filepath"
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
