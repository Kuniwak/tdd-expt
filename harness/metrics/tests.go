package metrics

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// TestUnits are the test units of a stage end (DR-102): the test files in
// the sense of DR-098 and assumption G32, and the suites and cases declared
// in them.
type TestUnits struct {
	Files, Suites, Cases int
}

// A call of a test function by its bare name, with modifiers such as .only,
// .skip or .each; t.test(...) of node:test (a subtest) and obj.it(...) are
// not counted, since the name must not follow a dot or an identifier.
var (
	suiteCall = regexp.MustCompile("(?:^|[^.\\w$])(?:describe|suite)(?:\\s*\\.\\s*\\w+)*\\s*[(`]")
	caseCall  = regexp.MustCompile("(?:^|[^.\\w$])(?:it|test)(?:\\s*\\.\\s*\\w+)*\\s*[(`]")
)

// CountTestCalls counts the declarations of suites (describe, suite) and of
// cases (it, test) in a source; a case table (.each) counts once.
func CountTestCalls(source string) (suites, cases int) {
	return len(suiteCall.FindAllStringIndex(source, -1)), len(caseCall.FindAllStringIndex(source, -1))
}

// CountTests counts the test units of a subject directory, skipping
// node_modules and .git.
func CountTests(dir string) (TestUnits, error) {
	files, err := TestFiles(dir)
	if err != nil {
		return TestUnits{}, err
	}
	var u TestUnits
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return TestUnits{}, err
		}
		s, c := CountTestCalls(string(b))
		u.Files, u.Suites, u.Cases = u.Files+1, u.Suites+s, u.Cases+c
	}
	return u, nil
}

// TestFiles returns the test files of a subject directory in the sense of
// DR-098 and assumption G32 (slash-separated, in walk order), skipping
// node_modules and .git.
func TestFiles(dir string) ([]string, error) {
	globals := false
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil && !e.IsDir() && compliance.GlobalsOn(e.Name(), b) {
			globals = true
		}
	}
	var files []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if isTwin(p) {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if compliance.IsTestFile(filepath.ToSlash(rel), string(b), globals) {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}
