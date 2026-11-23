// Package metrics computes the design metrics of formal-plan.md 3.7 from the
// code at the end of each stage of a trial (assumptions-goal2.md G1, G2).
// The static metrics come from static.mjs (TypeScript compiler API); the
// change metrics (F2) come from line diffs between consecutive stage ends.
package metrics

import (
	"math"
	"slices"
	"sort"
)

// Function is a function of the body with its line range (1-based, inclusive).
type Function struct {
	Name   string `json:"name"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	McCabe int    `json:"mccabe"`
	// Calls are the names this function calls directly (f() or this.f()),
	// including calls made in the anonymous functions inside it. Empty for
	// an anonymous function and the module's top level.
	Calls []string `json:"calls"`
}

// File is what static.mjs reports for one body file.
type File struct {
	Path      string     `json:"path"`
	SLOC      int        `json:"sloc"`
	Functions []Function `json:"functions"`
	Imports   []string   `json:"imports"`
	Regex     struct {
		Count     int `json:"count"`
		Chars     int `json:"chars"`
		Operators int `json:"operators"`
		// Structural counts the patterns with a group, an alternation or a
		// quantifier outside character classes; MaxChars is the length of
		// the longest pattern (audit 6).
		Structural int `json:"structural"`
		MaxChars   int `json:"maxChars"`
	} `json:"regex"`
	Escapes struct {
		Any        int `json:"any"`
		As         int `json:"as"`
		NonNull    int `json:"nonNull"`
		TSComments int `json:"tsComments"`
	} `json:"escapes"`
}

// Static is what static.mjs reports for one snapshot.
type Static struct {
	Files       []File `json:"files"`
	Duplication struct {
		DuplicatedTokens int `json:"duplicatedTokens"`
		Tokens           int `json:"tokens"`
	} `json:"duplication"`
}

// Values are the metrics of one stage end (formal-plan.md 3.7). They are
// reported as values, without a direction (DR-102). NaN means undefined
// (e.g. no functions).
type Values struct {
	// F1
	SLOC, McCabeSum, McCabeMean, McCabeMax, RegexCount, RegexChars, RegexOperators float64
	// McCabeMaxShare is McCabeMax / McCabeSum (audit 1).
	McCabeMaxShare float64
	// RegexStructural and RegexMaxChars sum Regex.Structural and take the
	// largest Regex.MaxChars over the files (audit 6).
	RegexStructural, RegexMaxChars float64
	// F2
	TouchedFiles, TouchedFunctions, Rework, CoChange, PropagationCost float64
	// TouchedFunctionShare (audit 7) as ChangeMetrics has it.
	TouchedFunctionShare float64
	// ReworkWithin is the additional rework rate of G2 as DR-108 revised it
	// (WithinStage.Share): the start lines changed at least once inside the
	// stage, undone changes included. BranchSwitches is its note, the git
	// checkout and git switch calls of the stage. Both are NaN without a
	// snapshot repository.
	ReworkWithin, BranchSwitches float64
	// McCabeMaxGrowth is McCabeMax minus that of the previous stage end (0
	// before the first), and McCabeMaxGrowthPos the sum of its positive values
	// up to this stage (audit 2). See Growth.
	McCabeMaxGrowth, McCabeMaxGrowthPos float64
	// F3
	Duplication float64
	// F4
	TypeEscapes float64
	// Shape of the code (DR-102)
	// NamedFunctions counts the functions other than anonymous ones and the
	// module's top level (audit 3).
	NamedFunctions float64
	// MutualRecursionMax is the size of the largest strongly connected
	// component of two or more named functions in the call graph, and
	// SelfRecursion the number of named functions calling themselves outside
	// such a component (audit 4).
	MutualRecursionMax, SelfRecursion float64
	// NewFunctionLines (audit 5) as ChangeMetrics has it.
	NewFunctionLines float64
	// Test units against named functions (DR-102): the test units at the
	// stage end (TestUnits) and, set by Growth, their step from the previous
	// stage end next to the step of NamedFunctions.
	TestFiles, TestSuites, TestCases                                         float64
	TestFilesGrowth, TestSuitesGrowth, TestCasesGrowth, NamedFunctionsGrowth float64
}

// StaticValues computes F1, F3, F4 and the propagation cost of F2.
func StaticValues(s Static) Values {
	var v Values
	n, maxM := 0, 0
	for _, f := range s.Files {
		v.SLOC += float64(f.SLOC)
		v.RegexCount += float64(f.Regex.Count)
		v.RegexChars += float64(f.Regex.Chars)
		v.RegexOperators += float64(f.Regex.Operators)
		v.RegexStructural += float64(f.Regex.Structural)
		v.RegexMaxChars = max(v.RegexMaxChars, float64(f.Regex.MaxChars))
		v.TypeEscapes += float64(f.Escapes.Any + f.Escapes.As + f.Escapes.NonNull + f.Escapes.TSComments)
		for _, fn := range f.Functions {
			v.McCabeSum += float64(fn.McCabe)
			maxM = max(maxM, fn.McCabe)
			n++
			if named(fn) {
				v.NamedFunctions++
			}
		}
	}
	v.McCabeMean, v.McCabeMax, v.McCabeMaxShare = math.NaN(), math.NaN(), math.NaN()
	if n > 0 {
		v.McCabeMean = v.McCabeSum / float64(n)
		v.McCabeMax = float64(maxM)
		v.McCabeMaxShare = v.McCabeMax / v.McCabeSum
	}
	v.Duplication = math.NaN()
	if s.Duplication.Tokens > 0 {
		v.Duplication = float64(s.Duplication.DuplicatedTokens) / float64(s.Duplication.Tokens)
	}
	v.PropagationCost = PropagationCost(s.Files)
	v.MutualRecursionMax, v.SelfRecursion = Recursion(s.Files)
	return v
}

// Recursion measures the call graph of the named functions of the body,
// whose vertices are the function names (functions of the same name in
// different files are one vertex). It returns the size of the largest
// strongly connected component of two or more vertices, and the number of
// vertices with an edge to themselves outside such components.
func Recursion(files []File) (mutualMax, selfOnly float64) {
	calls := map[string][]string{}
	for _, f := range files {
		for _, fn := range f.Functions {
			if named(fn) {
				calls[fn.Name] = append(calls[fn.Name], fn.Calls...)
			}
		}
	}
	for _, scc := range components(calls) {
		if len(scc) > 1 {
			mutualMax = max(mutualMax, float64(len(scc)))
			continue
		}
		if slices.Contains(calls[scc[0]], scc[0]) {
			selfOnly++
		}
	}
	return mutualMax, selfOnly
}

// components returns the strongly connected components of a graph given by
// adjacency lists (Tarjan); edges to unknown vertices are ignored.
func components(adj map[string][]string) [][]string {
	vertices := make([]string, 0, len(adj))
	for v := range adj {
		vertices = append(vertices, v)
	}
	sort.Strings(vertices)
	index, low, onStack := map[string]int{}, map[string]int{}, map[string]bool{}
	var stack []string
	var out [][]string
	var visit func(v string)
	visit = func(v string) {
		index[v], low[v] = len(index), len(index)
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adj[v] {
			if _, known := adj[w]; !known {
				continue
			}
			if _, seen := index[w]; !seen {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] != index[v] {
			return
		}
		var scc []string
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[w] = false
			scc = append(scc, w)
			if w == v {
				break
			}
		}
		out = append(out, scc)
	}
	for _, v := range vertices {
		if _, seen := index[v]; !seen {
			visit(v)
		}
	}
	return out
}

// named reports whether a function has a name of its own: not an anonymous
// function and not the module's top level.
func named(fn Function) bool {
	return fn.Name != "<anonymous>" && fn.Name != "<module>"
}

// PropagationCost is the density of the reachability matrix of the import
// graph, with every file reaching itself (MacCormack et al.).
func PropagationCost(files []File) float64 {
	n := len(files)
	if n == 0 {
		return math.NaN()
	}
	index := map[string]int{}
	for i, f := range files {
		index[f.Path] = i
	}
	reach := 0
	for i := range files {
		seen := map[int]bool{i: true}
		stack := []int{i}
		for len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, dep := range files[j].Imports {
				if k, ok := index[dep]; ok && !seen[k] {
					seen[k] = true
					stack = append(stack, k)
				}
			}
		}
		reach += len(seen)
	}
	return float64(reach) / float64(n*n)
}

// Change is the line diff of one file between two stage ends: the line
// numbers removed from the old version and added in the new one. A file
// absent on one side has all its lines on the other side.
type Change struct {
	Path    string
	Removed []int // line numbers in the old version
	Added   []int // line numbers in the new version
}

// ChangeMetrics are the F2 metrics of one stage measured on its diff.
type ChangeMetrics struct {
	TouchedFiles, TouchedFunctions, Rework, CoChange float64
	// TouchedFunctionShare is TouchedFunctions over the functions of the old
	// and the new version, both counted as TouchedFunctions counts them (by
	// file and name) (audit 7).
	TouchedFunctionShare float64
	// NewFunctionLines is the share of the added lines inside named
	// functions whose innermost named function is new at this stage (its file
	// and name were not in the old version). Undefined at the first stage
	// and without such lines (audit 5).
	NewFunctionLines float64
	// Touched is the set of body files the stage changed.
	Touched []string
}

// ChangeValues computes the F2 metrics of stage k from the diff between the
// ends of stages k-1 and k (G2). oldLines holds the number of lines of each
// file at the end of stage k-1. history holds the sets of body files touched
// at stages 1..k-1; the caller appends the returned touched set to it.
func ChangeValues(old, cur Static, oldLines map[string]int, changes []Change, history [][]string) ChangeMetrics {
	var touched []string
	inBody := map[string]bool{}
	for _, f := range old.Files {
		inBody[f.Path] = true
	}
	for _, f := range cur.Files {
		inBody[f.Path] = true
	}
	oldFns, curFns := functionsByFile(old), functionsByFile(cur)
	fnTouched := map[string]bool{}
	removed, total := 0, 0
	for _, f := range old.Files {
		total += oldLines[f.Path]
	}
	for _, c := range changes {
		if !inBody[c.Path] || (len(c.Removed) == 0 && len(c.Added) == 0) {
			continue
		}
		touched = append(touched, c.Path)
		for _, fn := range oldFns[c.Path] {
			if overlaps(fn, c.Removed) {
				fnTouched[c.Path+"\x00"+fn.Name] = true
			}
		}
		for _, fn := range curFns[c.Path] {
			if overlaps(fn, c.Added) {
				fnTouched[c.Path+"\x00"+fn.Name] = true
			}
		}
		if _, ok := oldFns[c.Path]; ok {
			removed += len(c.Removed)
		}
	}
	sort.Strings(touched)
	rework := math.NaN()
	if total > 0 {
		rework = float64(removed) / float64(total)
	}
	return ChangeMetrics{TouchedFiles: float64(len(touched)), TouchedFunctions: float64(len(fnTouched)), Rework: rework,
		CoChange: CoChange(cur, append(history, touched)), Touched: touched,
		TouchedFunctionShare: touchedShare(len(fnTouched), oldFns, curFns), NewFunctionLines: newFunctionLines(old, curFns, changes)}
}

func touchedShare(touched int, oldFns, curFns map[string][]Function) float64 {
	keys := map[string]bool{}
	for _, fns := range []map[string][]Function{oldFns, curFns} {
		for path, list := range fns {
			for _, fn := range list {
				keys[path+"\x00"+fn.Name] = true
			}
		}
	}
	if len(keys) == 0 {
		return math.NaN()
	}
	return float64(touched) / float64(len(keys))
}

func newFunctionLines(old Static, curFns map[string][]Function, changes []Change) float64 {
	if len(old.Files) == 0 {
		return math.NaN()
	}
	existed := map[string]bool{}
	for _, f := range old.Files {
		for _, fn := range f.Functions {
			existed[f.Path+"\x00"+fn.Name] = true
		}
	}
	inNew, inside := 0, 0
	for _, c := range changes {
		for _, l := range c.Added {
			fn, ok := innermostNamed(curFns[c.Path], l)
			if !ok {
				continue
			}
			inside++
			if !existed[c.Path+"\x00"+fn.Name] {
				inNew++
			}
		}
	}
	if inside == 0 {
		return math.NaN()
	}
	return float64(inNew) / float64(inside)
}

// innermostNamed returns the named function with the shortest range that
// contains the line.
func innermostNamed(fns []Function, line int) (Function, bool) {
	var best Function
	found := false
	for _, fn := range fns {
		if named(fn) && fn.Start <= line && line <= fn.End && (!found || fn.End-fn.Start < best.End-best.Start) {
			best, found = fn, true
		}
	}
	return best, found
}

// functionsByFile lists the functions of each body file; a file without
// functions maps to an empty list, so membership means "in the body".
func functionsByFile(s Static) map[string][]Function {
	m := map[string][]Function{}
	for _, f := range s.Files {
		m[f.Path] = append([]Function{}, f.Functions...)
	}
	return m
}

func overlaps(fn Function, lines []int) bool {
	for _, l := range lines {
		if fn.Start <= l && l <= fn.End {
			return true
		}
	}
	return false
}

// CoChange is the share of pairs of current body files that changed together
// in at least two stages.
func CoChange(cur Static, history [][]string) float64 {
	n := len(cur.Files)
	if n < 2 {
		return math.NaN()
	}
	inBody := map[string]bool{}
	for _, f := range cur.Files {
		inBody[f.Path] = true
	}
	count := map[[2]string]int{}
	for _, stage := range history {
		var fs []string
		for _, p := range stage {
			if inBody[p] {
				fs = append(fs, p)
			}
		}
		sort.Strings(fs)
		for i := range fs {
			for j := i + 1; j < len(fs); j++ {
				count[[2]string{fs[i], fs[j]}]++
			}
		}
	}
	coupled := 0
	for _, c := range count {
		if c >= 2 {
			coupled++
		}
	}
	return float64(coupled) / float64(n*(n-1)/2)
}
