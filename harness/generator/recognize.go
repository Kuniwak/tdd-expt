package generator

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Recognize reports whether x is in the generator's language — some tree in
// the language (InLanguage, with texts the generator can draw) prints to x
// in one style — and returns use(x), the inclusion-minimal use set over the
// trees found (formal-plan.md 1.4). It is used to decide Req_k for inputs
// that the subject's tests pass to parse (formal-plan.md 3.7, F5).
//
// Every tree it returns is checked by printing, so it never recognizes a
// string outside the language. It does not miss a string in the language
// either: the search keeps, for every span and role, one tree per reading
// (see reading), and drops no reading, so every use set of a tree in the
// language that prints to x is found (unions are built from two operands,
// see kind). The search has no bound on the trees it keeps; their number per
// span is bounded by the readings. It skips the spans that cannot hold a
// tree by their brackets, commas, and separators (see topLevel), so that the
// largest unions of appendix C (thousands of operands) take well under a
// second.
func Recognize(x string) ([]requirement.Element, bool) {
	return recognize(x, time.Time{})
}

// outOfTime is the panic of a recognizer past its deadline.
type outOfTime struct{}

// RecognizeWithin is Recognize that gives up once it has taken d, reporting
// ok false: the recognizer's search can take hours on very long inputs,
// such as thousands of nested nullables a test of the fixed agent passed to
// parse. The sensitivity analysis of DR-128 leaves such an input out, as an
// input whose requirement the harness cannot decide.
func RecognizeWithin(x string, d time.Duration) (use []requirement.Element, in, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, late := r.(outOfTime); !late {
				panic(r)
			}
			use, in, ok = nil, false, false
		}
	}()
	use, in = recognize(x, time.Now().Add(d))
	return use, in, true
}

// recognize is Recognize with a deadline (zero for none), past which it
// panics with outOfTime.
func recognize(x string, deadline time.Time) ([]requirement.Element, bool) {
	var uses [][]requirement.Element
	for _, s := range []Style{Compact, Spaced} {
		p := newRecognizer(x, s)
		p.deadline = deadline
		for _, t := range p.parse(typeRole, 0, len(x)) {
			if InLanguage(t) && textsOK(t) && t.Print(s) == x {
				uses = append(uses, t.Use())
			}
		}
	}
	if len(uses) == 0 {
		return nil, false
	}
	// The inclusion-minimal use set; requirement 6 (DR-089) makes it unique.
	for _, u := range uses {
		minimal := true
		for _, v := range uses {
			if !subset(u, v) {
				minimal = false
				break
			}
		}
		if minimal {
			return u, true
		}
	}
	return nil, false
}

func subset(a, b []requirement.Element) bool {
	for _, e := range a {
		if !slices.Contains(b, e) {
			return false
		}
	}
	return true
}

// span names the trees of role r for x[i:j]; with atom, only those whose
// kind is not a union.
type span struct {
	r    role
	i, j int
	atom bool
}

// reading is what the language checks of the ancestors of a tree can tell
// about it: its kind, the elements it uses, and the facts wellFormed asks of
// an operand. Two trees of a span and role with the same reading are
// interchangeable in any parent, so the search keeps only the first. Their
// number per span is bounded by the kinds and use sets, which is what bounds
// the search without dropping a tree of the language.
//
// The checks on the compact string (endsWithModulePath in wellFormed, "*/" in
// InLanguage) need no field: every tree the search builds for a span prints
// to that span in the recognizer's style, and the compact string is a
// function of it (the spaced style only adds the spaces of ", ", ": ", " | ",
// and " => ", whose other characters no quoted text contains).
type reading struct {
	kind                Kind
	use                 uint64
	leftOpen, rightOpen bool
	unknownInside       bool // innermost(n).Kind == Unknown
}

type recognizer struct {
	x     string
	style Style
	memo  map[span][]*Node
	lists map[listKey][]*listEntry
	uses  map[*Node]uint64
	// spans holds the span of each tree kept in memo, and known whether a
	// tree fills a role, so that wellFormed asks of an operand only once.
	spans map[*Node]span
	known map[nodeRole]bool
	check checker
	// next holds, for each position, the next comma, separator of a union,
	// arrow, and "<" at the same bracket depth (see topLevel).
	next []topLevel
	// depth is the bracket depth before each position, and fall the first
	// position after it where the depth is lower.
	depth, fall []int
	// deadline, when not zero, is when the search gives up (RecognizeWithin);
	// steps counts the calls of trees, at which it is checked.
	deadline time.Time
	steps    int
}

type nodeRole struct {
	n *Node
	r role
}

func newRecognizer(x string, s Style) *recognizer {
	p := &recognizer{x: x, style: s, memo: map[span][]*Node{}, lists: map[listKey][]*listEntry{},
		uses: map[*Node]uint64{}, spans: map[*Node]span{}, known: map[nodeRole]bool{}}
	p.check = checker{in: p.inRole, modulePathEnd: p.modulePathEnd}
	p.depth, p.next = scanTopLevel(x)
	p.fall = make([]int, len(x)+1)
	var stack []int // positions whose fall is not found yet
	for q := 0; q <= len(x); q++ {
		for len(stack) > 0 && p.depth[stack[len(stack)-1]] > p.depth[q] {
			p.fall[stack[len(stack)-1]] = q
			stack = stack[:len(stack)-1]
		}
		stack = append(stack, q)
	}
	for _, q := range stack {
		p.fall[q] = len(x) + 1
	}
	return p
}

// balanced reports whether the brackets of x[i:j] are balanced, as in the
// string of every tree.
func (p *recognizer) balanced(i, j int) bool {
	return p.depth[i] == p.depth[j] && p.fall[i] > j
}

// topLevel holds the positions, from some position i on, of the first
// comma, separator, arrow, and "<" at the bracket depth of i before the
// depth falls below it; -1 if there is none. The depth counts "(", "{", and
// "[" only: a ">" may close an application or end the arrow "=>", and "a=>"
// is also the optional "a=" before a closing ">". A separator is a "|", or a
// "/" that does not continue a module path; an arrow is a "=>" or a ":" after
// a ")" (of a function with a return type).
//
// They let the search skip spans that hold no tree without parsing them, as
// long as no "<" comes first (which may open an application that holds
// them). A tree prints its commas inside brackets, so no tree of x[i:j] has a
// comma at the depth of i. A tree of a kind other than a union with a
// separator at the depth of i must have it in the return type of an arrow
// function or a function (through prefix modifiers: a postfix modifier, an
// array, a member access, or a name cannot hold a union without brackets,
// see modifierOperandOK), so an arrow comes first. Brackets, separators, and
// arrows inside quoted texts do not occur in the language.
type topLevel struct{ comma, sep, arrow, angle int }

// before reports whether the position a (-1 for none) comes before b.
func before(a, b int) bool { return a >= 0 && a < b }

// commaFree reports whether x[i:j] may hold a tree as far as commas tell.
func (p *recognizer) commaFree(i, j int) bool {
	n := p.next[i]
	return !before(n.comma, j) || before(n.angle, n.comma)
}

// sepFree reports whether x[i:j] may hold a tree with no separator at its
// depth, or with one in a return type when arrows count.
func (p *recognizer) sepFree(i, j int, arrows bool) bool {
	n := p.next[i]
	return !before(n.sep, j) || before(n.angle, n.sep) || arrows && before(n.arrow, n.sep)
}

func scanTopLevel(x string) ([]int, []topLevel) {
	depth := make([]int, len(x)+1)
	for q := 0; q < len(x); q++ {
		depth[q+1] = depth[q]
		switch x[q] {
		case '(', '{', '[':
			depth[q+1]++
		case ')', '}', ']':
			depth[q+1]--
		}
	}
	// runStart[q] is where the run of path characters ending at q starts.
	runStart := make([]int, len(x)+1)
	for q := 1; q <= len(x); q++ {
		runStart[q] = q
		if isPathChar(x[q-1]) {
			runStart[q] = runStart[q-1]
		}
	}
	next := make([]topLevel, len(x)+1)
	type entry struct {
		depth int
		at    topLevel
	}
	stack := []entry{{depth[len(x)], topLevel{-1, -1, -1, -1}}}
	next[len(x)] = stack[0].at
	for q := len(x) - 1; q >= 0; q-- {
		for len(stack) > 0 && stack[len(stack)-1].depth > depth[q] {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 || stack[len(stack)-1].depth != depth[q] {
			stack = append(stack, entry{depth[q], topLevel{-1, -1, -1, -1}})
		}
		top := &stack[len(stack)-1].at
		switch {
		case x[q] == ',':
			top.comma = q
		case x[q] == '<':
			top.angle = q
		case x[q] == '|' || x[q] == '/' && !strings.HasSuffix(x[:runStart[q]], "module:"):
			top.sep = q
		case x[q] == '=' && q+1 < len(x) && x[q+1] == '>' || x[q] == ':' && q > 0 && x[q-1] == ')':
			top.arrow = q
		}
		next[q] = *top
	}
	return depth, next
}

func (p *recognizer) inRole(n *Node, r role) bool {
	key := nodeRole{n, r}
	if v, ok := p.known[key]; ok {
		return v
	}
	v := slices.Contains(kindsOf[r], n.Kind) && p.check.wellFormed(n, r)
	p.known[key] = v
	return v
}

// modulePathEnd reads the end of the span of a tree kept in memo, which has
// the same end as its compact string (see reading).
func (p *recognizer) modulePathEnd(n *Node) bool {
	if sp, ok := p.spans[n]; ok {
		return endsWithModulePath(p.x[sp.i:sp.j])
	}
	return compactEndsWithModulePath(n)
}

// use returns use(n) as a bit set, cached for the trees the search shares.
func (p *recognizer) use(n *Node) uint64 {
	if u, ok := p.uses[n]; ok {
		return u
	}
	u := uint64(1) << element[n.Kind]
	if n.Kind == Quoted && strings.ContainsRune(n.Text, '\\') {
		u |= 1 << escapeElement
	}
	for _, c := range n.Children {
		u |= p.use(c)
	}
	p.uses[n] = u
	return u
}

func (p *recognizer) reading(n *Node) reading {
	return reading{
		kind:          n.Kind,
		use:           p.use(n),
		leftOpen:      leftOpen(n),
		rightOpen:     rightOpen(n),
		unknownInside: innermost(n).Kind == Unknown,
	}
}

// parse returns one well-formed tree of role r for x[i:j] per reading.
//
// Every production parses only spans shorter than its own, so a call on a
// span already being parsed never happens.
func (p *recognizer) parse(r role, i, j int) []*Node {
	return p.trees(span{r, i, j, false})
}

// atoms returns one well-formed tree of a kind other than a union for x[i:j]
// per reading: the first operands of a union (see kind).
func (p *recognizer) atoms(i, j int) []*Node {
	if !p.sepFree(i, j, true) {
		return nil
	}
	return p.trees(span{typeRole, i, j, true})
}

func (p *recognizer) trees(key span) []*Node {
	if !p.deadline.IsZero() {
		p.steps++
		if p.steps%1024 == 0 && time.Now().After(p.deadline) {
			panic(outOfTime{})
		}
	}
	if !p.commaFree(key.i, key.j) || !p.balanced(key.i, key.j) {
		return nil
	}
	if v, ok := p.memo[key]; ok {
		return v
	}
	p.memo[key] = nil
	var out []*Node
	seen := map[reading]bool{}
	keep := func(n *Node) {
		if rd := p.reading(n); !seen[rd] {
			seen[rd] = true
			out = append(out, n)
		}
	}
	if !key.atom && key.r == typeRole {
		for _, n := range p.atoms(key.i, key.j) {
			keep(n)
		}
	}
	for _, k := range kindsOf[key.r] {
		if key.r == typeRole && key.atom == (k == Union || k == SlashUnion) {
			continue
		}
		for _, n := range p.kind(k, key.r, key.i, key.j) {
			if p.check.wellFormed(n, key.r) {
				p.spans[n] = key
				p.known[nodeRole{n, key.r}] = true
				keep(n)
			}
		}
	}
	p.memo[key] = out
	return out
}

// occurrences returns the positions in [i, j) where tok starts.
func (p *recognizer) occurrences(tok string, i, j int) []int {
	var at []int
	for m := i; m < j; {
		k := strings.Index(p.x[m:j], tok)
		if k < 0 {
			break
		}
		at = append(at, m+k)
		m += k + 1
	}
	return at
}

func (p *recognizer) has(i int, tok string) bool {
	return i >= 0 && i+len(tok) <= len(p.x) && p.x[i:i+len(tok)] == tok
}

// separators returns where the first operand of a union in x[i:j] may end:
// at sep, with no separator at the depth of i before it (see kind). Unless
// a "<" comes first, that is only the first separator at that depth.
func (p *recognizer) separators(i, j int, sep string) []int {
	n := p.next[i]
	if n.sep < 0 {
		return nil
	}
	if before(n.angle, n.sep) {
		return p.occurrences(sep, i+1, j)
	}
	m := n.sep - strings.Index(sep, strings.TrimSpace(sep)) // " | " starts before its "|"
	if m <= i || m+len(sep) > j || !p.has(m, sep) {
		return nil
	}
	return []int{m}
}

// list parses x[i:j] as at least least (0 or 1) elements of role r
// separated by sep. The parents of a list check nothing of its elements but
// their role and the elements they use, so list returns one list per use set.
func (p *recognizer) list(r role, i, j int, sep string, least int) [][]*Node {
	var out [][]*Node
	if least == 0 && i == j {
		out = append(out, nil)
	}
	if i < j {
		for _, e := range p.rest(listKey{r, i, j, sep}) {
			out = append(out, e.nodes())
		}
	}
	return out
}

// listKey names the lists of one or more elements of role r in x[a:j]
// separated by sep.
type listKey struct {
	r    role
	a, j int
	sep  string
}

// listEntry is a list of elements, kept as its first element and the rest.
type listEntry struct {
	head *Node
	tail *listEntry
	use  uint64
}

func (e *listEntry) nodes() []*Node {
	var out []*Node
	for ; e != nil; e = e.tail {
		out = append(out, e.head)
	}
	return out
}

// rest returns one list per use set of the lists of key: dynamic
// programming over the start of the list, shared by every list ending at j.
func (p *recognizer) rest(key listKey) []*listEntry {
	if v, ok := p.lists[key]; ok {
		return v
	}
	var out []*listEntry
	seen := map[uint64]bool{}
	add := func(head *Node, tail *listEntry) {
		u := p.use(head)
		if tail != nil {
			u |= tail.use
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, &listEntry{head: head, tail: tail, use: u})
		}
	}
	for _, t := range p.parse(key.r, key.a, key.j) {
		add(t, nil)
	}
	for _, m := range p.occurrences(key.sep, key.a+1, key.j) {
		tails := p.rest(listKey{key.r, m + len(key.sep), key.j, key.sep})
		if len(tails) == 0 {
			continue
		}
		for _, t := range p.parse(key.r, key.a, m) {
			for _, tail := range tails {
				add(t, tail)
			}
		}
	}
	p.lists[key] = out
	return out
}

func (p *recognizer) text(i, j int) string { return p.x[i:j] }

func (p *recognizer) kind(k Kind, r role, i, j int) []*Node {
	s := p.style
	var out []*Node
	leaf := func(text string) { out = append(out, &Node{Kind: k, Text: text}) }
	prefixed := func(pre string, valid func(string) bool) {
		if p.has(i, pre) && i+len(pre) <= j && valid(p.text(i+len(pre), j)) {
			leaf(p.text(i+len(pre), j))
		}
	}
	quoted := func(member bool) {
		if j-i >= 2 && p.x[i] == '"' && p.x[j-1] == '"' && validQuoted(p.text(i+1, j-1), member) {
			leaf(p.text(i+1, j-1))
		}
	}
	unary := func(childRole role, pre, post string, text string) {
		a, b := i+len(pre), j-len(post)
		if a > b || !p.has(i, pre) || !p.has(b, post) {
			return
		}
		for _, c := range p.parse(childRole, a, b) {
			out = append(out, &Node{Kind: k, Text: text, Children: []*Node{c}})
		}
	}
	switch k {
	case Name:
		if validIdent(p.text(i, j)) {
			leaf(p.text(i, j))
		}
	case NumberLiteral:
		if validNumber(p.text(i, j)) {
			leaf(p.text(i, j))
		}
	case FunctionName, All, Unknown:
		if p.text(i, j) == map[Kind]string{FunctionName: "function", All: "*", Unknown: "?"}[k] {
			leaf("")
		}
	case Module:
		prefixed("module:", func(t string) bool { return validPath(t, false) })
	case External:
		prefixed("external:", validIdent)
	case Event:
		prefixed("event:", validIdent)
	case Quoted:
		quoted(true)
	case StringLiteral:
		quoted(false)
	case Import:
		if p.has(i, `import("`) && j-i > len(`import("")`) && p.text(j-2, j) == `")` && validPath(p.text(i+8, j-2), true) {
			leaf(p.text(i+8, j-2))
		}
	case StaticMember, InstanceMember, InnerMember:
		op := map[Kind]byte{StaticMember: '.', InstanceMember: '#', InnerMember: '~'}[k]
		ownerRole, memberR := nameRole, memberRole
		if r == plainNameRole {
			ownerRole, memberR = plainNameRole, plainNameRole
		}
		for m := i + 1; m < j-1; m++ {
			if p.x[m] != op {
				continue
			}
			for _, o := range p.parse(ownerRole, i, m) {
				for _, mem := range p.parse(memberR, m+1, j) {
					if r == plainNameRole && mem.Kind != Name {
						continue
					}
					out = append(out, &Node{Kind: k, Children: []*Node{o, mem}})
				}
			}
		}
	case Union, SlashUnion:
		// The operands of nested unions, read from the left, are the trees
		// of kinds other than a union, separated by "|" and "/". The union
		// of the first of them and of the union of the rest prints alike,
		// uses the same elements, and is in the language too, since the
		// operand before each "/" is now the shortest one that ends there.
		// Its reading may differ only in the kind of union, which no parent
		// tells apart. So the search builds unions of two operands, the
		// first of which is not a union; the second may be any tree.
		//
		// Nor does the first operand hold a separator at its depth. Such an
		// operand is an arrow function or a function with a return type
		// (behind prefix modifiers, see topLevel) whose return type holds
		// the separator; the union of the same function returning only the
		// first operand of that return type, and of the union of the rest,
		// prints alike, uses the same elements, and is in the language with
		// a reading that differs only in the kind of union.
		sep := "/"
		if k == Union {
			sep = s.around("|")
		}
		for _, m := range p.separators(i, j, sep) {
			if k == SlashUnion && endsWithModulePath(p.text(i, m)) {
				continue
			}
			if !p.sepFree(i, m, false) {
				continue // see above
			}
			for _, a := range p.atoms(i, m) {
				for _, b := range p.parse(typeRole, m+len(sep), j) {
					out = append(out, &Node{Kind: k, Children: []*Node{a, b}})
				}
			}
		}
	case Paren:
		unary(typeRole, "(", ")", "")
	case ArrayPostfix:
		unary(typeRole, "", "[]", "")
	case PrefixNullable, PrefixNonNull, PrefixVariadic:
		unary(typeRole, modifierToken[k], "", "")
	case PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic:
		unary(typeRole, "", modifierToken[k], "")
	case Typeof:
		unary(plainNameRole, "typeof ", "", "")
	case DotApply, Apply:
		open := "<"
		if k == DotApply {
			open = ".<"
		}
		if j-i < 3 || p.x[j-1] != '>' {
			break
		}
		for _, m := range p.occurrences(open, i+1, j-1) {
			for _, base := range p.parse(nameRole, i, m) {
				for _, args := range p.list(typeRole, m+len(open), j-1, s.comma(), 1) {
					out = append(out, &Node{Kind: k, Children: append([]*Node{base}, args...)})
				}
			}
		}
	case Record:
		if j-i >= 3 && p.x[i] == '{' && p.x[j-1] == '}' {
			for _, cs := range p.list(entryRole, i+1, j-1, s.comma(), 1) {
				out = append(out, &Node{Kind: k, Children: cs})
			}
		}
	case Field:
		if validIdent(p.text(i, j)) {
			leaf(p.text(i, j))
		}
		out = append(out, p.named(k, i, j, "", s.colon())...)
	case OptionalField, OptionalParam:
		out = append(out, p.named(k, i, j, "", "?"+s.colon())...)
	case Param:
		out = append(out, p.named(k, i, j, "", s.colon())...)
	case RestParam:
		out = append(out, p.named(k, i, j, "...", s.colon())...)
	case IndexSignature:
		if !p.has(i, "[") {
			break
		}
		mid := "]" + s.colon()
		for _, m := range p.occurrences(mid, i+1, j) {
			for _, key := range p.named(Param, i+1, m, "", s.colon()) {
				for _, v := range p.parse(typeRole, m+len(mid), j) {
					out = append(out, &Node{Kind: k, Text: key.Text, Children: []*Node{key.Children[0], v}})
				}
			}
		}
	case Function:
		if j-i >= len("function()") && p.has(i, "function(") && p.x[j-1] == ')' {
			for _, args := range p.funcArgs(i+len("function("), j-1) {
				out = append(out, &Node{Kind: k, Children: args})
			}
		}
	case FunctionReturn:
		for _, m := range p.occurrences(")"+s.colon(), i, j) {
			for _, f := range p.kind(Function, typeRole, i, m+1) {
				for _, ret := range p.parse(typeRole, m+1+len(s.colon()), j) {
					out = append(out, &Node{Kind: k, Children: []*Node{f, ret}})
				}
			}
		}
	case Arrow:
		if !p.has(i, "(") {
			break
		}
		arrow := ")" + s.around("=>")
		for _, m := range p.occurrences(arrow, i+1, j) {
			out = append(out, p.signature(k, "", i+1, m, m+len(arrow), j)...)
		}
	case MethodSignature, ConstructSignature:
		for _, m := range p.occurrences("(", i+1, j) {
			name := p.text(i, m)
			if k == ConstructSignature && name != "new" || k == MethodSignature && !validMethodName(name) {
				continue
			}
			text := ""
			if k == MethodSignature {
				text = name
			}
			closing := ")" + s.colon()
			for _, c := range p.occurrences(closing, m+1, j) {
				out = append(out, p.signature(k, text, m+1, c, c+len(closing), j)...)
			}
		}
	}
	return out
}

// named parses pre + identifier + sep + type, for a node whose Text is the
// identifier and whose only child is the type.
func (p *recognizer) named(k Kind, i, j int, pre, sep string) []*Node {
	var out []*Node
	if !p.has(i, pre) {
		return nil
	}
	for _, m := range p.occurrences(sep, i+len(pre)+1, j) {
		id := p.text(i+len(pre), m)
		if !validIdent(id) {
			continue
		}
		for _, t := range p.parse(typeRole, m+len(sep), j) {
			out = append(out, &Node{Kind: k, Text: id, Children: []*Node{t}})
		}
	}
	return out
}

// signature builds a node with parameters in [pi, pj) and the return type in [ri, rj).
func (p *recognizer) signature(k Kind, text string, pi, pj, ri, rj int) []*Node {
	var out []*Node
	for _, params := range p.list(paramRole, pi, pj, p.style.comma(), 0) {
		for _, ret := range p.parse(typeRole, ri, rj) {
			out = append(out, &Node{Kind: k, Text: text, Children: append(slices.Clone(params), ret)})
		}
	}
	return out
}

// funcArgs parses the parameters of function(...): types, the first of which
// may be this:T or new:T.
func (p *recognizer) funcArgs(i, j int) [][]*Node {
	out := p.list(typeRole, i, j, p.style.comma(), 0)
	for _, pre := range []string{"this:", "new:"} {
		if !p.has(i, pre) {
			continue
		}
		k := FunctionThis
		if pre == "new:" {
			k = FunctionNew
		}
		ends := append(p.occurrences(p.style.comma(), i+len(pre), j), j)
		for _, m := range ends {
			for _, t := range p.parse(typeRole, i+len(pre), m) {
				first := &Node{Kind: k, Children: []*Node{t}}
				if m == j {
					out = append(out, []*Node{first})
					continue
				}
				for _, rest := range p.list(typeRole, m+len(p.style.comma()), j, p.style.comma(), 1) {
					out = append(out, append([]*Node{first}, rest...))
				}
			}
		}
	}
	return out
}

// Texts the generator can draw (text.go).

func validIdent(s string) bool {
	if len(s) == 0 || len(s) > maxIdentLen || !strings.ContainsRune(identFirst, rune(s[0])) || slices.Contains(reserved, s) && !drawnAsName(s) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !strings.ContainsRune(identRest, rune(s[i])) {
			return false
		}
	}
	return true
}

// validMethodName excludes "new": "{new(): a}" would read as both a method
// named new {39} and a construct signature {40} (assumptions-goal2.md G46).
func validMethodName(s string) bool {
	return validIdent(s) && s != "new"
}

func validPath(s string, relative bool) bool {
	if relative {
		if !strings.HasPrefix(s, "./") {
			return false
		}
		s = s[2:]
	}
	segs := strings.Split(s, "/")
	if len(segs) > 3 {
		return false
	}
	for _, seg := range segs {
		if !validIdent(seg) {
			return false
		}
	}
	return true
}

// validQuoted checks the content of a quoted member name (with escapes) or a
// string literal. Its length counts an escape as one character.
func validQuoted(s string, member bool) bool {
	n := 0
	for i := 0; i < len(s); i++ {
		switch {
		case member && s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
		case !strings.ContainsRune(quotedChars, rune(s[i])):
			return false
		}
		n++
	}
	return n >= 1 && n <= maxIdentLen
}

func validNumber(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0 && n < 1000 && strconv.Itoa(n) == s
}

// textsOK reports whether every text in the tree is one the generator draws.
func textsOK(n *Node) bool {
	ok := true
	switch n.Kind {
	case Name, External, Event, Field, OptionalField, Param, OptionalParam, RestParam, IndexSignature:
		ok = validIdent(n.Text)
	case MethodSignature:
		ok = validMethodName(n.Text)
	case Module:
		ok = validPath(n.Text, false)
	case Import:
		ok = validPath(n.Text, true)
	case Quoted:
		ok = validQuoted(n.Text, true)
	case StringLiteral:
		ok = validQuoted(n.Text, false)
	case NumberLiteral:
		ok = validNumber(n.Text)
	}
	for _, c := range n.Children {
		ok = ok && textsOK(c)
	}
	return ok
}
