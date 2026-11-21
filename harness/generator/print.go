package generator

import "strings"

// Style is the whitespace style of printing. The tree does not record
// whitespace; the same tree prints compactly or with spaces after separators.
type Style int

const (
	Compact Style = iota
	Spaced
)

// Print returns the string of the tree. Printing never adds parentheses: a
// Paren node prints them, and every other layout prints its operands as is.
func (n *Node) Print(s Style) string {
	var b strings.Builder
	n.print(&b, s)
	return b.String()
}

func (s Style) comma() string {
	if s == Spaced {
		return ", "
	}
	return ","
}

func (s Style) colon() string {
	if s == Spaced {
		return ": "
	}
	return ":"
}

func (s Style) around(op string) string {
	if s == Spaced {
		return " " + op + " "
	}
	return op
}

func (n *Node) print(b *strings.Builder, s Style) {
	c := n.Children
	list := func(nodes []*Node, sep string) {
		for i, x := range nodes {
			if i > 0 {
				b.WriteString(sep)
			}
			x.print(b, s)
		}
	}
	switch n.Kind {
	case Name, NumberLiteral:
		b.WriteString(n.Text)
	case FunctionName:
		b.WriteString("function")
	case All:
		b.WriteString("*")
	case Unknown:
		b.WriteString("?")
	case Module:
		b.WriteString("module:" + n.Text)
	case External:
		b.WriteString("external:" + n.Text)
	case Event:
		b.WriteString("event:" + n.Text)
	case Quoted, StringLiteral:
		b.WriteString(`"` + n.Text + `"`)
	case Import:
		b.WriteString(`import("` + n.Text + `")`)
	case StaticMember, InstanceMember, InnerMember:
		c[0].print(b, s)
		b.WriteString(map[Kind]string{StaticMember: ".", InstanceMember: "#", InnerMember: "~"}[n.Kind])
		c[1].print(b, s)
	case Union:
		list(c, s.around("|"))
	case SlashUnion:
		list(c, "/")
	case Paren:
		b.WriteString("(")
		c[0].print(b, s)
		b.WriteString(")")
	case DotApply, Apply:
		c[0].print(b, s)
		if n.Kind == DotApply {
			b.WriteString(".")
		}
		b.WriteString("<")
		list(c[1:], s.comma())
		b.WriteString(">")
	case ArrayPostfix:
		c[0].print(b, s)
		b.WriteString("[]")
	case Record:
		b.WriteString("{")
		list(c, s.comma())
		b.WriteString("}")
	case Field:
		b.WriteString(n.Text)
		if len(c) == 1 {
			b.WriteString(s.colon())
			c[0].print(b, s)
		}
	case OptionalField, OptionalParam:
		b.WriteString(n.Text + "?" + s.colon())
		c[0].print(b, s)
	case Param:
		b.WriteString(n.Text + s.colon())
		c[0].print(b, s)
	case RestParam:
		b.WriteString("..." + n.Text + s.colon())
		c[0].print(b, s)
	case PrefixNullable, PrefixNonNull, PrefixVariadic:
		b.WriteString(map[Kind]string{PrefixNullable: "?", PrefixNonNull: "!", PrefixVariadic: "..."}[n.Kind])
		c[0].print(b, s)
	case PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic:
		c[0].print(b, s)
		b.WriteString(map[Kind]string{PostfixOptional: "=", PostfixNullable: "?", PostfixNonNull: "!", PostfixVariadic: "..."}[n.Kind])
	case Function:
		b.WriteString("function(")
		list(c, s.comma())
		b.WriteString(")")
	case FunctionReturn:
		c[0].print(b, s)
		b.WriteString(s.colon())
		c[1].print(b, s)
	case FunctionThis:
		b.WriteString("this:")
		c[0].print(b, s)
	case FunctionNew:
		b.WriteString("new:")
		c[0].print(b, s)
	case Typeof:
		b.WriteString("typeof ")
		c[0].print(b, s)
	case IndexSignature:
		b.WriteString("[" + n.Text + s.colon())
		c[0].print(b, s)
		b.WriteString("]" + s.colon())
		c[1].print(b, s)
	case Arrow:
		b.WriteString("(")
		list(c[:len(c)-1], s.comma())
		b.WriteString(")" + s.around("=>"))
		c[len(c)-1].print(b, s)
	case MethodSignature, ConstructSignature:
		if n.Kind == ConstructSignature {
			b.WriteString("new")
		} else {
			b.WriteString(n.Text)
		}
		b.WriteString("(")
		list(c[:len(c)-1], s.comma())
		b.WriteString(")" + s.colon())
		c[len(c)-1].print(b, s)
	default:
		panic("generator: unknown kind")
	}
}
