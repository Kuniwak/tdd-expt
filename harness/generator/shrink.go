package generator

import (
	"slices"
	"strings"
)

// ShrinkString returns a locally minimal string derived from s by deleting
// characters while keep holds (formal-plan.md 1.6). keep must hold for s.
// Each step takes, among the deletions of one or more consecutive characters
// for which keep holds, the shortest result, and the lexicographically first
// among equals; it stops when no deletion keeps keep.
func ShrinkString(s string, keep func(string) bool) string {
	for {
		rs := []rune(s)
		var best string
		found := false
		for width := len(rs); width >= 1; width-- {
			for i := 0; i+width <= len(rs); i++ {
				c := string(slices.Concat(rs[:i], rs[i+width:]))
				if found && !shorterOrFirst(c, best) {
					continue
				}
				if keep(c) {
					best, found = c, true
				}
			}
			if found {
				break
			}
		}
		if !found {
			return s
		}
		s = best
	}
}

// shorterOrFirst reports whether a precedes b in the order of formal-plan.md
// 1.6: fewer characters first, then lexicographic.
func shorterOrFirst(a, b string) bool {
	la, lb := len([]rune(a)), len([]rune(b))
	if la != lb {
		return la < lb
	}
	return a < b
}

// ShrinkTree returns a locally minimal tree derived from n while keep holds
// (formal-plan.md 1.6). keep must hold for n, and receives the string of each
// candidate printed in style s. Each step takes the candidate whose string is
// shortest, then lexicographically first; it stops when no candidate keeps keep.
// Candidates replace a node by the name "a" or by one of its children, drop an
// element of a list, or shorten an identifier or literal to one character;
// candidates outside the generator's language are skipped.
func ShrinkTree(n *Node, s Style, keep func(*Node) bool) *Node {
	for {
		var best *Node
		bestStr := ""
		for _, c := range candidates(n) {
			if !InLanguage(c) {
				continue
			}
			cs := c.Print(s)
			if best != nil && !shorterOrFirst(cs, bestStr) {
				continue
			}
			if keep(c) {
				best, bestStr = c, cs
			}
		}
		if best == nil {
			return n
		}
		n = best
	}
}

// candidates returns the trees one shrinking step away from n.
func candidates(n *Node) []*Node {
	var out []*Node
	// Replace n by the name "a".
	if n.Kind != Name {
		out = append(out, &Node{Kind: Name, Text: "a"})
	}
	// Replace n by a child that can stand where n stands.
	if typeKind(n.Kind) {
		for _, c := range typeChildren(n) {
			out = append(out, c)
		}
	}
	// Shorten the text.
	if short := shortText(n); short != n.Text {
		out = append(out, &Node{Kind: n.Kind, Text: short, Children: n.Children})
	}
	// Drop a list element.
	if lo, ok := minChildren(n.Kind); ok && len(n.Children) > lo {
		first := listStart(n.Kind)
		end := len(n.Children)
		if n.Kind == Arrow || n.Kind == MethodSignature || n.Kind == ConstructSignature {
			end-- // the return type stays
		}
		for i := first; i < end; i++ {
			out = append(out, &Node{Kind: n.Kind, Text: n.Text, Children: slices.Delete(slices.Clone(n.Children), i, i+1)})
		}
	}
	// Shrink a child in place; candidates outside the language are dropped
	// by the caller.
	for i, c := range n.Children {
		for _, cc := range candidates(c) {
			children := slices.Clone(n.Children)
			children[i] = cc
			out = append(out, &Node{Kind: n.Kind, Text: n.Text, Children: children})
		}
	}
	return out
}

func typeKind(k Kind) bool {
	return slices.Contains(kindsOf[typeRole], k)
}

// typeChildren returns the children of n that are type expressions.
func typeChildren(n *Node) []*Node {
	var out []*Node
	for i, c := range n.Children {
		if isMemberAccess(n.Kind) && i == 1 {
			continue // a member name is not a type
		}
		if typeKind(c.Kind) {
			out = append(out, c)
		}
		if c.Kind == Field || c.Kind == OptionalField || c.Kind == Param || c.Kind == OptionalParam ||
			c.Kind == RestParam || c.Kind == FunctionThis || c.Kind == FunctionNew {
			out = append(out, typeChildren(c)...)
		}
	}
	return out
}

// minChildren returns the fewest children of a list kind.
func minChildren(k Kind) (int, bool) {
	switch k {
	case Union, SlashUnion:
		return 2, true
	case DotApply, Apply:
		return 2, true
	case Record:
		return 1, true
	case Function:
		return 0, true
	case Arrow, MethodSignature, ConstructSignature:
		return 1, true
	}
	return 0, false
}

func listStart(k Kind) int {
	if k == DotApply || k == Apply {
		return 1 // the base stays
	}
	return 0
}

func shortText(n *Node) string {
	switch n.Kind {
	case Name, External, Event, Field, OptionalField, Param, OptionalParam, RestParam, MethodSignature, IndexSignature:
		return "a"
	case Module:
		return "a"
	case Import:
		return "./a"
	case NumberLiteral:
		return "1"
	case StringLiteral:
		return "a"
	case Quoted:
		if strings.ContainsRune(n.Text, '\\') {
			return `\\`
		}
		return "a"
	}
	return n.Text
}
