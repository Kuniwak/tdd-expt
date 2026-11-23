package compliance

import (
	"maps"
	"path"
	"regexp"
	"sort"
	"strings"
)

// entry is the module the scorer loads (formal-plan.md A.0).
const entry = "src/index.ts"

var relativeImport = regexp.MustCompile(`(?:from\s*|import\s*\(\s*|require\s*\(\s*|import\s+)['"](\.{1,2}/[^'"]*)['"]`)

// resolveExts are the extensions tried for an import without one, and for
// a .js import of a TypeScript file.
var resolveExts = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// BodyFiles returns the code files reachable from src/index.ts through
// relative imports (the body of assumption G1), read with the regular
// expression of the imports rather than a parser (assumption G63).
func BodyFiles(read Files) map[string]bool {
	body := map[string]bool{}
	queue := []string{entry}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if body[p] {
			continue
		}
		src, ok := read(p)
		if !ok {
			continue
		}
		body[p] = true
		for _, m := range relativeImport.FindAllStringSubmatch(src, -1) {
			if r, ok := resolve(read, path.Join(path.Dir(p), m[1])); ok {
				queue = append(queue, r)
			}
		}
	}
	return body
}

// resolve finds the file an import path names: as written, with its
// JavaScript extension swapped for a TypeScript one, with an extension
// added, or as a directory index.
func resolve(read Files, p string) (string, bool) {
	cands := []string{p}
	if ext := path.Ext(p); ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs" {
		base := strings.TrimSuffix(p, ext)
		cands = append(cands, base+strings.Replace(ext, "j", "t", 1))
	}
	for _, e := range resolveExts {
		cands = append(cands, p+e)
	}
	for _, e := range resolveExts {
		cands = append(cands, p+"/index"+e)
	}
	for _, c := range cands {
		if _, ok := read(c); ok && codeFile.MatchString(c) {
			return c, true
		}
	}
	return "", false
}

// Refactoring counts the body edits of DR-106 metric 7 (assumption G63).
type Refactoring struct {
	// BodyEdits are the snapshots that changed a body file.
	BodyEdits int
	// Judged are the body edits that are callable and have an earlier
	// callable snapshot to compare with.
	Judged int
	// Preserving are the judged edits that change no test and leave the
	// agreement on the stage's fixed inputs as it was.
	Preserving int
}

// Share is Preserving over Judged; ok is false when nothing was judged.
func (r Refactoring) Share() (float64, bool) {
	if r.Judged == 0 {
		return 0, false
	}
	return float64(r.Preserving) / float64(r.Judged), true
}

func (r *Refactoring) add(o Refactoring) {
	r.BodyEdits += o.BodyEdits
	r.Judged += o.Judged
	r.Preserving += o.Preserving
}

// StageRefactoring is the count of one stage.
type StageRefactoring struct {
	Stage int
	Refactoring
}

// Refactor counts, for every snapshot that changed a body file, whether it
// kept parse's behavior on the fixed inputs of its stage and changed no
// test. eval evaluates a snapshot on the fixed inputs of a stage. An edit
// is compared with the last callable snapshot before it, of any stage,
// evaluated on the same inputs; uncallable edits are left out, as in the
// judgment of test-first (DR-097).
func Refactor(turns []Turn, ordered []Snapshot, body, testChange map[string]bool, eval func(Snapshot, int) (Evaluation, error)) (Refactoring, []StageRefactoring, error) {
	at := map[int]*Refactoring{}
	for i, s := range ordered {
		if !body[s.Commit] {
			continue
		}
		k := turns[s.Turn].Stage
		if at[k] == nil {
			at[k] = &Refactoring{}
		}
		r := at[k]
		r.BodyEdits++
		cur, err := eval(s, k)
		if err != nil {
			return Refactoring{}, nil, err
		}
		if !cur.Callable {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			prev, err := eval(ordered[j], k)
			if err != nil {
				return Refactoring{}, nil, err
			}
			if !prev.Callable {
				continue
			}
			r.Judged++
			if !testChange[s.Commit] && maps.Equal(cur.Agreed, prev.Agreed) {
				r.Preserving++
			}
			break
		}
	}
	var stages []int
	for k := range at {
		stages = append(stages, k)
	}
	sort.Ints(stages)
	var total Refactoring
	out := make([]StageRefactoring, len(stages))
	for i, k := range stages {
		out[i] = StageRefactoring{Stage: k, Refactoring: *at[k]}
		total.add(*at[k])
	}
	return total, out, nil
}
