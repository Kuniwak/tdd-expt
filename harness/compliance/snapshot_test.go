package compliance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// repo is a snapshot repository built commit by commit.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	r := repo{t, t.TempDir()}
	r.git("init", "-q")
	return r
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return string(out)
}

func (r repo) write(p, s string) {
	r.t.Helper()
	_ = os.MkdirAll(filepath.Dir(filepath.Join(r.dir, p)), 0o755)
	if err := os.WriteFile(filepath.Join(r.dir, p), []byte(s), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commit records the work tree as a snapshot of tool call id.
func (r repo) commit(id string) string {
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", id+" Bash")
	return r.git("rev-parse", "HEAD")[:40]
}

func TestSnapshots_Edits_shouldTellCodeEditsAndBodyEdits(t *testing.T) {
	// setup
	r := newRepo(t)
	r.write("src/index.ts", "export * from './parser.js';\n")
	r.write("src/parser.ts", "export const parse = (s: string) => s;\n")
	first := r.commit("t1")
	r.write("check.mjs", "import { parse } from './src/index.ts';\n")
	check := r.commit("t2")
	r.write("src/parser.ts", "export const parse = (s: string) => s.trim();\n")
	body := r.commit("t3")
	r.write("notes.md", "x\n")
	notes := r.commit("t4")
	r.git("rm", "-q", "src/parser.ts")
	r.write("src/index.ts", "export const parse = (s: string) => s;\n")
	inline := r.commit("t5")
	s := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}

	// execute and assert: a check script is code but not body; a deleted
	// body file is a body edit (it was reached before the change).
	for _, tc := range []struct {
		name       string
		commit     string
		code, body bool
	}{{"first", first, true, true}, {"check", check, true, false}, {"body", body, true, true}, {"notes", notes, false, false}, {"inline", inline, true, true}} {
		code, b, err := s.Edits(tc.commit)
		if err != nil || code != tc.code || b != tc.body {
			t.Errorf("%s: want code %v body %v, got %v %v (%v)", tc.name, tc.code, tc.body, code, b, err)
		}
	}
}

func TestSnapshots_File_shouldReadAFileOfACommitOrItsParent(t *testing.T) {
	// setup
	r := newRepo(t)
	r.write("a.mjs", "one\n")
	r.commit("t1")
	r.git("rm", "-q", "a.mjs")
	c := r.commit("t2")
	s := compliance.Snapshots{GitDir: filepath.Join(r.dir, ".git")}

	// execute
	_, inCommit := s.File(c, "a.mjs")
	got, inParent := s.File(c+"^", "a.mjs")

	// assert
	if inCommit || !inParent || got != "one\n" {
		t.Errorf("got %q %v %v", got, inCommit, inParent)
	}
}
