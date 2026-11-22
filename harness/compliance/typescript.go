package compliance

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var (
	codeFile         = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	typescriptImport = regexp.MustCompile(`(from\s+|require\(\s*|import\(\s*)['"]typescript['"]`)
)

// ImportsTypeScript reports whether the body code under dir loads the
// typescript package (formal-plan.md 3.6: such trials are marked). Body code
// is every code file outside node_modules except the test files, the files
// the replay's frameworks reported tests in (DR-090).
func ImportsTypeScript(dir string, testFiles map[string]bool) (bool, error) {
	found := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() || !codeFile.MatchString(rel) || testFiles[rel] {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		found = found || typescriptImport.Match(b)
		return nil
	})
	return found, err
}
