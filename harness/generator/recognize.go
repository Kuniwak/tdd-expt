package generator

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Recognize reports whether x is in the generator's language — some tree in
// the language (InLanguage, with texts the generator can draw) prints to x
// in one style — and returns use(x), the inclusion-minimal use set over the
// trees found (formal-plan.md 1.4). It is used to decide Req_k for inputs
// that the subject's tests pass to parse (formal-plan.md 3.7, F5).
//
// Every tree it returns is checked by printing, so it never recognizes a
// string outside the language. It may miss a string in the language (it
// keeps at most maxParses trees per span); a missed string is treated as
// outside the generator's range, so Req_k gives reject or none for it.
func Recognize(x string) ([]requirement.Element, bool) {
	var uses [][]requirement.Element
	for _, s := range []Style{Compact, Spaced} {
		p := &recognizer{x: x, style: s, memo: map[span][]*Node{}}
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

// maxParses bounds the trees kept per span and role.
const maxParses = 16

type span struct {
	r    role
	i, j int
}

type recognizer struct {
	x     string
	style Style
	memo  map[span][]*Node
}

func (p *recognizer) parse(r role, i, j int) []*Node {
	key := span{r, i, j}
	if v, ok := p.memo[key]; ok {
		return v
	}
	p.memo[key] = nil // a left-recursive call on the same span finds nothing
	var out []*Node
	add := func(n *Node) {
		if len(out) < maxParses && wellFormed(n, r) {
			out = append(out, n)
		}
	}
	for _, k := range kindsOf[r] {
		for _, n := range p.kind(k, r, i, j) {
			add(n)
		}
	}
	p.memo[key] = out
	return out
}

// occurrences returns the positions in [i, j) where tok starts.
func (p *recognizer) occurrences(tok string, i, j int) []int {
	var at []int
	for m := i; m+len(tok) <= j; m++ {
		if p.x[m:m+len(tok)] == tok {
			at = append(at, m)
		}
	}
	return at
}

func (p *recognizer) has(i int, tok string) bool {
	return i >= 0 && i+len(tok) <= len(p.x) && p.x[i:i+len(tok)] == tok
}

// list parses x[i:j] as at least min elements of role r separated by sep.
func (p *recognizer) list(r role, i, j int, sep string, min int) [][]*Node {
	var out [][]*Node
	if min == 0 && i == j {
		out = append(out, nil)
	}
	var rec func(i int, acc []*Node)
	rec = func(i int, acc []*Node) {
		if len(out) >= maxParses {
			return
		}
		for _, t := range p.parse(r, i, j) {
			if len(acc)+1 >= max(min, 1) {
				out = append(out, append(slices.Clone(acc), t))
			}
		}
		for _, m := range p.occurrences(sep, i, j) {
			for _, t := range p.parse(r, i, m) {
				rec(m+len(sep), append(slices.Clone(acc), t))
			}
		}
	}
	if i < j {
		rec(i, nil)
	}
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
		sep := "/"
		if k == Union {
			sep = s.around("|")
		}
		for _, cs := range p.list(typeRole, i, j, sep, 2) {
			out = append(out, &Node{Kind: k, Children: cs})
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
