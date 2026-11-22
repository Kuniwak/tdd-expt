package generator

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// role is the kind of position a node fills in its parent.
type role int

const (
	typeRole      role = iota // any type expression
	nameRole                  // an owner of a member or a base of an application
	plainNameRole             // an operand of typeof: a name or a namepath of names
	memberRole                // a member name after ".", "#", or "~"
	entryRole                 // a record entry
	paramRole                 // a parameter of an arrow function or a signature
	funcArgRole               // a parameter of function(...): a type, or this:/new: first
)

var kindsOf = map[role][]Kind{
	typeRole: {Name, StaticMember, InstanceMember, InnerMember, Union, Paren, DotApply, Apply,
		ArrayPostfix, Record, All, PrefixNullable, PrefixNonNull, PrefixVariadic, PostfixOptional,
		Module, External, Event, PostfixNullable, PostfixNonNull, Function, FunctionReturn, Typeof,
		Unknown, StringLiteral, NumberLiteral, SlashUnion, PostfixVariadic, Arrow, FunctionName, Import},
	nameRole:      {Name, StaticMember, InstanceMember, InnerMember, Module, External, Event, Import},
	plainNameRole: {Name, StaticMember},
	memberRole:    {Name, Event, Quoted},
	entryRole:     {Field, OptionalField, IndexSignature, MethodSignature, ConstructSignature},
	paramRole:     {Param, OptionalParam, RestParam},
	funcArgRole:   {}, // handled by funcArgs
}

// minSize is the smallest Size of a tree rooted at each kind.
var minSize = func() [kindCount]int {
	var m [kindCount]int
	for k := range m {
		m[k] = 1
	}
	for _, k := range []Kind{StaticMember, InstanceMember, InnerMember, Paren, ArrayPostfix, Record,
		PrefixNullable, PrefixNonNull, PrefixVariadic, PostfixOptional, PostfixNullable, PostfixNonNull,
		PostfixVariadic, Typeof, Arrow, OptionalField, Param, OptionalParam, RestParam,
		MethodSignature, ConstructSignature, FunctionThis, FunctionNew} {
		m[k] = 2
	}
	for _, k := range []Kind{Union, SlashUnion, DotApply, Apply, FunctionReturn, IndexSignature} {
		m[k] = 3
	}
	return m
}()

// hasChildren reports whether a kind always has children that add depth.
func hasChildren(k Kind) bool {
	return minSize[k] > 1 && !isMemberAccess(k)
}

// modifiers are the kinds that must not wrap a node of the same kind or the
// lone unknown type (formal-plan.md 1.5).
var modifiers = map[Kind]bool{
	PrefixNullable: true, PrefixNonNull: true, PrefixVariadic: true, PostfixOptional: true,
	PostfixNullable: true, PostfixNonNull: true, PostfixVariadic: true,
}

// GenerateContaining returns a tree generated as by Generate from a shape
// drawn from d, conditioned on using element e: trees without e are drawn
// again (formal-plan.md 1.5, the per-turn scope). It panics if no tree uses e
// within maxTries draws.
func GenerateContaining(rng *rand.Rand, k int, d Distribution, e requirement.Element) *Node {
	for i := 0; i < maxTries; i++ {
		shape := d.Draw(rng)
		n := Generate(rng, k, shape.Size, shape.Depth)
		if slices.Contains(n.Use(), e) {
			return n
		}
	}
	panic(fmt.Sprintf("generator: no tree at stage %d used element %d in %d tries", k, e, maxTries))
}

// maxTries bounds the draws of GenerateContaining.
const maxTries = 10_000_000

// generation holds the state of generating one tree. Every choice goes
// through intN, so that enumerating all choices enumerates every tree the
// generator can produce (see Enumerate).
type generation struct {
	intN func(n int) int
	// retry is called where generation draws again; it returns only if
	// drawing again is allowed.
	retry func()
	// minimalTexts makes identifiers and literals minimal, for enumeration.
	minimalTexts bool
	// identifiers, if not nil, are the identifiers enumeration draws from.
	identifiers []string
	stage       int
}

func randomGeneration(rng *rand.Rand, k int) generation {
	return generation{intN: rng.IntN, retry: func() {}, stage: k}
}

// Generate returns a random tree whose elements are all introduced at stage k,
// of size as close to size as the stage allows, and of depth at most depth.
// Trees whose string contains "*/" are drawn again (DR-087): it arises when a
// "*" ends the left operand of a "/" union.
func Generate(rng *rand.Rand, k int, size, depth int) *Node {
	g := randomGeneration(rng, k)
	return g.tree(size, depth)
}

func (g *generation) tree(size, depth int) *Node {
	for {
		n := g.node(typeRole, size, depth, nil)
		if !strings.Contains(n.Print(Compact), "*/") {
			return n
		}
		g.retry()
	}
}

func (g *generation) allowed(k Kind) bool {
	return element[k].Introduced(g.stage)
}

// candidates returns the kinds allowed for the role that fit the budget.
// excluded lists kinds the parent forbids.
func (g *generation) candidates(r role, size, depth int, excluded []Kind) []Kind {
	var fit, any []Kind
	for _, k := range kindsOf[r] {
		if !g.allowed(k) || slices.Contains(excluded, k) || (depth < 2 && hasChildren(k)) {
			continue
		}
		any = append(any, k)
		if minSize[k] <= size {
			fit = append(fit, k)
		}
	}
	if len(fit) > 0 {
		return fit
	}
	// Nothing fits the size: take the smallest allowed kinds.
	smallest := -1
	var small []Kind
	for _, k := range any {
		switch {
		case smallest < 0 || minSize[k] < smallest:
			smallest, small = minSize[k], []Kind{k}
		case minSize[k] == smallest:
			small = append(small, k)
		}
	}
	return small
}

func (g *generation) pick(ks []Kind) Kind {
	if len(ks) == 0 {
		panic("generator: no kind can fill the position at this stage")
	}
	return ks[g.intN(len(ks))]
}

// split divides total into n parts of at least min each at random. With no
// parts, the total is dropped.
func (g *generation) split(total, n, min int) []int {
	if n == 0 {
		return nil
	}
	parts := make([]int, n)
	for i := range parts {
		parts[i] = min
	}
	for rest := total - n*min; rest > 0; rest-- {
		parts[g.intN(n)]++
	}
	return parts
}

// count chooses how many children an n-ary node gets: at least lo, and at
// most what the budget allows with children of size per.
func (g *generation) count(size, lo, per int) int {
	hi := max(lo, size/per)
	return lo + g.intN(hi-lo+1)
}

func (g *generation) node(r role, size, depth int, excluded []Kind) *Node {
	k := g.pick(g.candidates(r, size, depth, excluded))
	n := &Node{Kind: k}
	rest := size - 1
	switch k {
	case Name:
		n.Text = g.identifier()
	case Module:
		n.Text = g.path(false)
	case External, Event:
		n.Text = g.identifier()
	case Quoted:
		n.Text = g.quotedText(true)
	case StringLiteral:
		n.Text = g.quotedText(false)
	case NumberLiteral:
		n.Text = g.number()
	case Import:
		n.Text = g.path(true)
	case All, Unknown, FunctionName:
	case StaticMember, InstanceMember, InnerMember:
		// import("...") is followed only by ".", and a typeof operand
		// has plain names only.
		ownerRole, segment, ownerExcluded := nameRole, memberRole, []Kind(nil)
		if k != StaticMember {
			ownerExcluded = []Kind{Import}
		}
		if r == plainNameRole {
			ownerRole, segment = plainNameRole, plainNameRole
		}
		n.Children = []*Node{g.node(ownerRole, rest, depth, ownerExcluded), g.node(segment, 1, 1, []Kind{StaticMember})}
	case Union:
		m := g.count(rest, 2, 1)
		for _, s := range g.split(rest, m, 1) {
			n.Children = append(n.Children, g.node(typeRole, s, depth-1, nil))
		}
	case SlashUnion:
		n.Children = g.slashOperands(rest, depth-1)
	case Paren:
		n.Children = []*Node{g.node(typeRole, rest, depth-1, nil)}
	case ArrayPostfix:
		n.Children = []*Node{g.modified(k, rest, depth-1)}
	case PrefixNullable, PrefixNonNull, PrefixVariadic, PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic:
		n.Children = []*Node{g.modified(k, rest, depth-1)}
	case Typeof:
		n.Children = []*Node{g.node(plainNameRole, rest, depth-1, nil)}
	case DotApply, Apply:
		m := g.count(rest-1, 1, 1)
		parts := g.split(rest, m+1, 1)
		n.Children = []*Node{g.node(nameRole, parts[0], depth-1, []Kind{Import})}
		for _, s := range parts[1:] {
			n.Children = append(n.Children, g.node(typeRole, s, depth-1, nil))
		}
	case Record:
		m := g.count(rest, 1, 2)
		for _, s := range g.split(rest, m, 1) {
			n.Children = append(n.Children, g.node(entryRole, s, depth-1, nil))
		}
	case Field:
		n.Text = g.identifier()
		if rest >= 1 && depth >= 2 && g.intN(4) != 0 {
			n.Children = []*Node{g.node(typeRole, rest, depth-1, nil)}
		}
	case OptionalField, Param, OptionalParam, RestParam:
		n.Text = g.identifier()
		n.Children = []*Node{g.node(typeRole, rest, depth-1, nil)}
	case IndexSignature:
		n.Text = g.identifier()
		parts := g.split(rest, 2, 1)
		n.Children = []*Node{g.node(typeRole, parts[0], depth-1, nil), g.node(typeRole, parts[1], depth-1, nil)}
	case Arrow, MethodSignature, ConstructSignature:
		if k == MethodSignature {
			n.Text = g.methodName()
		}
		n.Children = g.params(rest, depth)
	case Function:
		n.Children = g.funcArgs(rest, depth)
	case FunctionReturn:
		parts := g.split(rest, 2, 1)
		f := &Node{Kind: Function, Children: g.funcArgs(parts[0]-1, depth-1)}
		n.Children = []*Node{f, g.node(typeRole, parts[1], depth-1, nil)}
	default:
		panic("generator: unknown kind")
	}
	return n
}

// endsWithModulePath reports whether the end of s could continue a module
// path: whether s matches module:[A-Za-z0-9_/]*$. It looks only at the end
// of s, since the recognizer asks it of many spans.
func endsWithModulePath(s string) bool {
	q := len(s)
	for q > 0 && isPathChar(s[q-1]) {
		q--
	}
	return strings.HasSuffix(s[:q], "module:")
}

func isPathChar(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '_' || c == '/'
}

// slashOperands returns the operands of a "/" union. The operands are drawn
// again while one before a "/" ends with a module path, since "module:a/b"
// is also a single module path (formal-plan.md 1.5 requirement 6, DR-085).
func (g *generation) slashOperands(size, depth int) []*Node {
	for {
		m := g.count(size, 2, 1)
		var ops []*Node
		ok := true
		for i, s := range g.split(size, m, 1) {
			op := g.node(typeRole, s, depth, nil)
			if i < m-1 && endsWithModulePath(op.Print(Compact)) {
				ok = false
			}
			ops = append(ops, op)
		}
		if ok {
			return ops
		}
		g.retry()
	}
}

// modifierToken is the token each modifier prints before or after its operand.
var modifierToken = map[Kind]string{
	PrefixNullable: "?", PrefixNonNull: "!", PrefixVariadic: "...",
	PostfixOptional: "=", PostfixNullable: "?", PostfixNonNull: "!", PostfixVariadic: "...",
}

func isPrefix(k Kind) bool {
	return k == PrefixNullable || k == PrefixNonNull || k == PrefixVariadic
}

// rightOpen reports whether a postfix operator printed after n, without
// parentheses, could attach to a part of n instead of n.
func rightOpen(n *Node) bool {
	switch n.Kind {
	case Union, SlashUnion, Arrow, FunctionReturn:
		return true
	case PrefixNullable, PrefixNonNull, PrefixVariadic:
		return rightOpen(n.Children[0])
	}
	return false
}

// leftOpen reports whether a prefix operator printed before n, without
// parentheses, could attach to a part of n instead of n.
func leftOpen(n *Node) bool {
	switch n.Kind {
	case Union, SlashUnion:
		return true
	case PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic, ArrayPostfix:
		return leftOpen(n.Children[0])
	}
	return false
}

// modified returns the operand of modifier k (or of the array postfix). The
// operand is drawn again while
//   - its string would stack the same token next to the modifier's (for
//     example "......a" through ...(a[]) printed without parentheses), or
//   - the modifier could attach to a part of it, which may move a "?", "!",
//     or "..." between its prefix and postfix elements (for example
//     "()=>?!?[]"), making use(x) ambiguous (formal-plan.md 1.5 requirement 6).
//
// The operand of a modifier is never the lone unknown type (formal-plan.md 1.5).
func (g *generation) modified(k Kind, size, depth int) *Node {
	for {
		c := g.node(typeRole, size, depth, nil)
		if !modifierOperandOK(k, c) {
			g.retry()
			continue
		}
		return c
	}
}

// params returns the parameters and the return type of an arrow function or a
// signature: zero or more parameters, then the return type.
func (g *generation) params(size, depth int) []*Node {
	m := 0
	if size >= 3 && depth >= 3 {
		m = g.intN(size/2 + 1)
	}
	parts := g.split(size, m+1, 1)
	var out []*Node
	for i := 0; i < m; i++ {
		out = append(out, g.node(paramRole, max(parts[i], 2), depth-1, nil))
	}
	return append(out, g.node(typeRole, parts[m], depth-1, nil))
}

// funcArgs returns the parameters of function(...): zero or more types, the
// first of which may be this: or new: when the stage allows.
func (g *generation) funcArgs(size, depth int) []*Node {
	if size <= 0 || depth < 2 {
		return nil
	}
	m := g.count(size, 0, 1)
	var out []*Node
	for i, s := range g.split(size, m, 1) {
		// this: and new: are nodes of their own, so their type is one level
		// deeper than the other parameters.
		var ctx []Kind
		for _, k := range []Kind{FunctionThis, FunctionNew} {
			if g.allowed(k) && s >= 2 && depth >= 3 {
				ctx = append(ctx, k)
			}
		}
		if i == 0 && len(ctx) > 0 && g.intN(3) == 0 {
			k := g.pick(ctx)
			out = append(out, &Node{Kind: k, Children: []*Node{g.node(typeRole, s-1, depth-2, nil)}})
			continue
		}
		out = append(out, g.node(typeRole, s, depth-1, nil))
	}
	return out
}
