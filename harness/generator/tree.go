// Package generator generates the inputs scored at each stage
// (formal-plan.md 1.5): valid inputs as syntax trees printed to strings, with
// the set of syntax elements each uses, and invalid inputs as typo-like
// mutations of valid ones (DR-085).
package generator

import (
	"slices"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Kind is the kind of a syntax tree node. Each kind belongs to the syntax
// element of the stage that introduces it (formal-plan.md 1.2).
type Kind int

const (
	Name               Kind = iota // e1: identifier
	StaticMember                   // e2: owner.member
	Union                          // e3: a|b
	Paren                          // e4: (T)
	DotApply                       // e5: Base.<T, ...>
	ArrayPostfix                   // e6: T[]
	Record                         // e7: {entry, ...}
	Field                          // e7: key or key: T (a record entry)
	All                            // e8: *
	PrefixNullable                 // e9: ?T
	PrefixNonNull                  // e10: !T
	PrefixVariadic                 // e11: ...T
	PostfixOptional                // e12: T=
	InstanceMember                 // e13: owner#member
	InnerMember                    // e14: owner~member
	Module                         // e15: module:path/to
	External                       // e16: external:Name
	Event                          // e17: event:Name (a member name or a name)
	Quoted                         // e18 (e19 if escaped): "member" (a member name)
	Apply                          // e20: Base<T, ...>
	PostfixNullable                // e21: T?
	PostfixNonNull                 // e22: T!
	Function                       // e23: function(T, ...)
	FunctionReturn                 // e24: function(...): T (wraps a Function)
	FunctionThis                   // e25: this:T (first parameter of a Function)
	FunctionNew                    // e26: new:T (first parameter of a Function)
	Typeof                         // e27: typeof name
	Unknown                        // e28: ?
	StringLiteral                  // e29: "text"
	NumberLiteral                  // e30: 42
	SlashUnion                     // e31: a/b
	PostfixVariadic                // e32: T...
	IndexSignature                 // e33: [key: T]: U (a record entry)
	Arrow                          // e34: (params) => T
	FunctionName                   // e35: function
	Import                         // e36: import("path")
	OptionalField                  // e37: key?: T (a record entry)
	OptionalParam                  // e38: name?: T (a parameter)
	MethodSignature                // e39: name(params): T (a record entry)
	ConstructSignature             // e40: new(params): T (a record entry)
	RestParam                      // e41: ...name: T (a parameter)
	Param                          // part of e34: name: T (a parameter)
	kindCount
)

// element maps each kind to its syntax element; Param belongs to the arrow
// function type (e34) whose parameters it forms.
var element = [kindCount]requirement.Element{
	Name: 1, StaticMember: 2, Union: 3, Paren: 4, DotApply: 5, ArrayPostfix: 6,
	Record: 7, Field: 7, All: 8, PrefixNullable: 9, PrefixNonNull: 10,
	PrefixVariadic: 11, PostfixOptional: 12, InstanceMember: 13, InnerMember: 14,
	Module: 15, External: 16, Event: 17, Quoted: 18, Apply: 20,
	PostfixNullable: 21, PostfixNonNull: 22, Function: 23, FunctionReturn: 24,
	FunctionThis: 25, FunctionNew: 26, Typeof: 27, Unknown: 28,
	StringLiteral: 29, NumberLiteral: 30, SlashUnion: 31, PostfixVariadic: 32,
	IndexSignature: 33, Arrow: 34, FunctionName: 35, Import: 36,
	OptionalField: 37, OptionalParam: 38, MethodSignature: 39,
	ConstructSignature: 40, RestParam: 41, Param: 34,
}

// Version identifies the generator's grammar and the numbering of kinds.
// Stored samples record it, and loading a sample of another version fails,
// since the integer kinds in a stored tree would be read differently.
const Version = "2026-11-22.1"

// escapeElement is the element of backslash escapes inside a quoted member name.
const escapeElement requirement.Element = 19

// Node is a syntax tree node. Text holds the identifier, path, or literal
// content of the node, without quotes or prefixes. Children holds the
// operands in source order; see Print for the layout of each kind.
type Node struct {
	Kind     Kind
	Text     string
	Children []*Node
}

// Use returns use(x) of the tree: the sorted set of syntax elements it uses.
func (n *Node) Use() []requirement.Element {
	set := map[requirement.Element]bool{}
	n.collect(set)
	use := make([]requirement.Element, 0, len(set))
	for e := range set {
		use = append(use, e)
	}
	slices.Sort(use)
	return use
}

func (n *Node) collect(set map[requirement.Element]bool) {
	set[element[n.Kind]] = true
	if n.Kind == Quoted && strings.ContainsRune(n.Text, '\\') {
		set[escapeElement] = true
	}
	for _, c := range n.Children {
		c.collect(set)
	}
}

// Size returns the number of nodes as appendix C counts them: the member name
// of a member access is part of that node, as in jsdoctypeparser's AST.
func (n *Node) Size() int {
	size := 1
	for i, c := range n.Children {
		if isMemberAccess(n.Kind) && i == 1 {
			continue
		}
		size += c.Size()
	}
	return size
}

// Depth returns the number of nodes on the longest root-to-leaf path as
// appendix C counts it: a namepath adds no depth to its owner.
func (n *Node) Depth() int {
	depth := 0
	for i, c := range n.Children {
		if isMemberAccess(n.Kind) {
			if i == 0 {
				depth = max(depth, c.Depth()-1)
			}
			continue
		}
		depth = max(depth, c.Depth())
	}
	return depth + 1
}

func isMemberAccess(k Kind) bool {
	return k == StaticMember || k == InstanceMember || k == InnerMember
}
