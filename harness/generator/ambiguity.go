package generator

import (
	"slices"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Ambiguity is a string that derivations with different use sets produce.
type Ambiguity struct {
	Input string
	Uses  [][]requirement.Element
}

// FindReservedAmbiguities is FindAmbiguities with every identifier drawn from
// "a" and one reserved word, for each reserved word other than "function",
// which the generator never draws (assumptions-goal2.md G46). It covers the
// reserved words not drawn as names too, so that a new measurement
// (reserved.tsv) needs no new enumeration. One word at a time keeps the
// number of derivations, and the memory, small; a string with two different
// reserved words is not enumerated.
func FindReservedAmbiguities(k, maxSize int) []Ambiguity {
	var out []Ambiguity
	for _, w := range reserved {
		if w != "function" {
			out = append(out, collectAmbiguities(enumeratedDerivations(k, maxSize, []string{"a", w}), func(string) bool { return true })...)
		}
	}
	return out
}

// derivations calls visit with the printed string and the use set of every
// derivation of a tree of a target size up to maxSize at stage k, in both
// styles.
func derivations(k, maxSize int) func(visit func(string, []requirement.Element)) {
	return enumeratedDerivations(k, maxSize, nil)
}

// enumeratedDerivations is derivations with identifiers drawn from
// identifiers (see enumerate).
func enumeratedDerivations(k, maxSize int, identifiers []string) func(visit func(string, []requirement.Element)) {
	return func(visit func(string, []requirement.Element)) {
		for size := 1; size <= maxSize; size++ {
			enumerate(k, size, size, identifiers, func(n *Node) {
				u := n.Use()
				for _, s := range []Style{Compact, Spaced} {
					visit(n.Print(s), u)
				}
			})
		}
	}
}

// FindAmbiguities enumerates the trees of every target size up to maxSize at
// stage k, prints them in both styles, and returns the strings for which
// use(x) is not well defined (formal-plan.md 1.5 requirement 6): some
// derivation uses a strict superset of another's elements (it is not
// minimal), or the minimal use sets are not unique.
func FindAmbiguities(k, maxSize int) []Ambiguity {
	return collectAmbiguities(derivations(k, maxSize), func(string) bool { return true })
}

// collectAmbiguities returns, in order of first appearance, the strings that
// keep accepts and that each yields with more than one use set.
func collectAmbiguities(each func(visit func(string, []requirement.Element)), keep func(string) bool) []Ambiguity {
	uses := map[string][][]requirement.Element{}
	var order []string
	each(func(in string, u []requirement.Element) {
		if !keep(in) {
			return
		}
		if _, seen := uses[in]; !seen {
			order = append(order, in)
		}
		if !slices.ContainsFunc(uses[in], func(v []requirement.Element) bool { return slices.Equal(v, u) }) {
			uses[in] = append(uses[in], u)
		}
	})
	var out []Ambiguity
	for _, in := range order {
		if us := uses[in]; len(us) > 1 {
			out = append(out, Ambiguity{Input: in, Uses: us})
		}
	}
	return out
}
