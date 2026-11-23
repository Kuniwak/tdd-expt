package generator

import (
	"slices"
	"strings"
)

// InLanguage reports whether the generator could produce the tree at some
// stage: every node fills a role its kind may fill and meets the constraints
// that keep use(x) unique (see generation.modified and slashOperands). The
// shrinker keeps its candidates in the language.
func InLanguage(n *Node) bool {
	return inRole(n, typeRole) && !strings.Contains(n.Print(Compact), "*/")
}

func inRole(n *Node, r role) bool {
	return slices.Contains(kindsOf[r], n.Kind) && wellFormed(n, r)
}

func wellFormed(n *Node, r role) bool {
	return checker{in: inRole, modulePathEnd: compactEndsWithModulePath}.wellFormed(n, r)
}

func compactEndsWithModulePath(n *Node) bool {
	return endsWithModulePath(n.Print(Compact))
}

// checker decides wellFormed with the checks it asks of the operands: in
// tells whether an operand fills a role, and modulePathEnd whether the
// compact string of an operand ends with a module path. The recognizer gives
// checks that remember their answers for the trees it shares.
type checker struct {
	in            func(n *Node, r role) bool
	modulePathEnd func(n *Node) bool
}

func (k checker) allIn(nodes []*Node, r role) bool {
	for _, c := range nodes {
		if !k.in(c, r) {
			return false
		}
	}
	return true
}

func (k checker) wellFormed(n *Node, r role) bool {
	c := n.Children
	switch n.Kind {
	case Name, Module, External, Event, Quoted, StringLiteral, NumberLiteral, Import, All, Unknown, FunctionName:
		return len(c) == 0
	case StaticMember, InstanceMember, InnerMember:
		if len(c) != 2 {
			return false
		}
		if r == plainNameRole {
			return k.in(c[0], plainNameRole) && c[1].Kind == Name && len(c[1].Children) == 0
		}
		return k.in(c[0], nameRole) && (n.Kind == StaticMember || c[0].Kind != Import) && k.in(c[1], memberRole)
	case Union:
		return len(c) >= 2 && k.allIn(c, typeRole)
	case SlashUnion:
		if len(c) < 2 || !k.allIn(c, typeRole) {
			return false
		}
		for _, op := range c[:len(c)-1] {
			if k.modulePathEnd(op) {
				return false
			}
		}
		return true
	case Paren:
		return len(c) == 1 && k.in(c[0], typeRole)
	case ArrayPostfix, PrefixNullable, PrefixNonNull, PrefixVariadic, PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic:
		return len(c) == 1 && k.in(c[0], typeRole) && modifierOperandOK(n.Kind, c[0])
	case Typeof:
		return len(c) == 1 && k.in(c[0], plainNameRole)
	case DotApply, Apply:
		return len(c) >= 2 && k.in(c[0], nameRole) && c[0].Kind != Import && k.allIn(c[1:], typeRole)
	case Record:
		return len(c) >= 1 && k.allIn(c, entryRole)
	case Field:
		return len(c) <= 1 && k.allIn(c, typeRole)
	case OptionalField, Param, OptionalParam, RestParam, FunctionThis, FunctionNew:
		return len(c) == 1 && k.in(c[0], typeRole)
	case IndexSignature:
		return len(c) == 2 && k.allIn(c, typeRole)
	case Arrow, MethodSignature, ConstructSignature:
		return len(c) >= 1 && k.allIn(c[:len(c)-1], paramRole) && k.in(c[len(c)-1], typeRole)
	case Function:
		for i, a := range c {
			if i == 0 && (a.Kind == FunctionThis || a.Kind == FunctionNew) {
				if !k.wellFormed(a, funcArgRole) {
					return false
				}
				continue
			}
			if !k.in(a, typeRole) {
				return false
			}
		}
		return true
	case FunctionReturn:
		return len(c) == 2 && c[0].Kind == Function && k.wellFormed(c[0], typeRole) && k.in(c[1], typeRole)
	}
	return false
}

// modifierOperandOK reports whether c may be the operand of modifier k (or of
// the array postfix): the modifier must not be able to attach to a part of c
// when printed without parentheses, which would make use(x) ambiguous
// (formal-plan.md 1.5 requirement 6, DR-089).
//
// A nullable "?" (prefix or postfix) must not reach the lone unknown type "?"
// through a chain of modifiers: "??" reads as either the prefix or the postfix
// "?" on the unknown type, and so do "?!?" and "?...?" (DR-089). The other
// modifiers may apply to the unknown type ("...?", "?=", "!?").
func modifierOperandOK(k Kind, c *Node) bool {
	if (k == PrefixNullable || k == PostfixNullable) && innermost(c).Kind == Unknown {
		return false
	}
	return !(isPrefix(k) && leftOpen(c) || !isPrefix(k) && rightOpen(c))
}

// innermost follows a chain of modifiers and array postfixes to its operand.
func innermost(c *Node) *Node {
	for {
		switch c.Kind {
		case PrefixNullable, PrefixNonNull, PrefixVariadic, PostfixOptional, PostfixNullable, PostfixNonNull, PostfixVariadic, ArrayPostfix:
			c = c.Children[0]
		default:
			return c
		}
	}
}
