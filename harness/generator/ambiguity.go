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

// FindAmbiguities enumerates the trees of every target size up to maxSize at
// stage k, prints them in both styles, and returns the strings for which
// use(x) is not well defined (formal-plan.md 1.5 requirement 6): some
// derivation uses a strict superset of another's elements (it is not
// minimal), or the minimal use sets are not unique.
func FindAmbiguities(k, maxSize int) []Ambiguity {
	uses := map[string][][]requirement.Element{}
	var order []string
	for size := 1; size <= maxSize; size++ {
		Enumerate(k, size, size, func(n *Node) {
			u := n.Use()
			for _, s := range []Style{Compact, Spaced} {
				in := n.Print(s)
				if _, seen := uses[in]; !seen {
					order = append(order, in)
				}
				if !slices.ContainsFunc(uses[in], func(v []requirement.Element) bool { return slices.Equal(v, u) }) {
					uses[in] = append(uses[in], u)
				}
			}
		})
	}
	var out []Ambiguity
	for _, in := range order {
		if us := uses[in]; len(us) > 1 {
			out = append(out, Ambiguity{Input: in, Uses: us})
		}
	}
	return out
}
