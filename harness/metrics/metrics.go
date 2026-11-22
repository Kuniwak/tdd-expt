// Package metrics computes the design metrics of formal-plan.md 3.7 from the
// code at the end of each stage of a trial (assumptions-goal2.md G1, G2).
// The static metrics come from static.mjs (TypeScript compiler API); the
// change metrics (F2) come from line diffs between consecutive stage ends.
package metrics

import (
	"math"
	"sort"
)

// Function is a function of the body with its line range (1-based, inclusive).
type Function struct {
	Name   string `json:"name"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	McCabe int    `json:"mccabe"`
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

// Values are the metrics of one stage end; every metric is better when
// smaller. NaN means undefined (e.g. no functions); such a metric is a tie
// in the pair comparison.
type Values struct {
	// F1
	SLOC, McCabeSum, McCabeMean, McCabeMax, RegexCount, RegexChars, RegexOperators float64
	// F2
	TouchedFiles, TouchedFunctions, Rework, CoChange, PropagationCost float64
	// F3
	Duplication float64
	// F4
	TypeEscapes float64
}

// Families groups the metrics as formal-plan.md 3.7 does (F1 to F4; F5 is
// measured separately).
var Families = [][]string{
	{"SLOC", "McCabeSum", "McCabeMean", "McCabeMax", "RegexCount", "RegexChars", "RegexOperators"},
	{"TouchedFiles", "TouchedFunctions", "Rework", "CoChange", "PropagationCost"},
	{"Duplication"},
	{"TypeEscapes"},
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
		v.TypeEscapes += float64(f.Escapes.Any + f.Escapes.As + f.Escapes.NonNull + f.Escapes.TSComments)
		for _, fn := range f.Functions {
			v.McCabeSum += float64(fn.McCabe)
			maxM = max(maxM, fn.McCabe)
			n++
		}
	}
	v.McCabeMean, v.McCabeMax = math.NaN(), math.NaN()
	if n > 0 {
		v.McCabeMean = v.McCabeSum / float64(n)
		v.McCabeMax = float64(maxM)
	}
	v.Duplication = math.NaN()
	if s.Duplication.Tokens > 0 {
		v.Duplication = float64(s.Duplication.DuplicatedTokens) / float64(s.Duplication.Tokens)
	}
	v.PropagationCost = PropagationCost(s.Files)
	return v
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

// ChangeValues computes the F2 metrics of stage k from the diff between the
// ends of stages k-1 and k (G2). oldLines holds the number of lines of each
// file at the end of stage k-1. history holds the sets of body files touched
// at stages 1..k-1; the caller appends the returned touched set to it.
func ChangeValues(old, cur Static, oldLines map[string]int, changes []Change, history [][]string) (touchedFiles, touchedFunctions, rework, coChange float64, touched []string) {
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
	rework = math.NaN()
	if total > 0 {
		rework = float64(removed) / float64(total)
	}
	return float64(len(touched)), float64(len(fnTouched)), rework, CoChange(cur, append(history, touched)), touched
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
