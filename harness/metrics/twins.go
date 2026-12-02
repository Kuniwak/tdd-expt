package metrics

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// isTwin reports whether p is a .mjs file the scorer wrote next to the
// subject's .ts file of the same name (scorer/server/load.mjs). The scorer
// overwrites a file of that name, so it is never the subject's own (DR-145).
func isTwin(p string) bool {
	base, ok := strings.CutSuffix(p, ".mjs")
	if !ok || strings.HasSuffix(base, ".d") {
		return false
	}
	_, err := os.Stat(base + ".ts")
	return err == nil
}

// CopyWithoutTwins copies a stage end's scoring copy to dst without the
// scorer's twins, node_modules, .git and symbolic links, so that only what
// the subject wrote is measured (DR-145). src stays as it is.
func CopyWithoutTwins(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 || isTwin(p) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}
