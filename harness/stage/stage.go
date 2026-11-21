// Package stage defines the stages of the experiment task (formal-plan.md 1.2,
// 1.8, appendix A.2).
package stage

// Dialect is the JSDoc type dialect a syntax stage belongs to.
type Dialect int

const (
	JSDoc Dialect = iota
	Closure
	JSDuck
	TypeScript
)

// First stage of each dialect (formal-plan.md 1.2).
const (
	FirstJSDoc      = 1
	FirstClosure    = 20
	FirstJSDuck     = 29
	FirstTypeScript = 33
)

// LastSyntax is the last stage that adds a syntax element.
const LastSyntax = 41

// DialectOf returns d(k) for a syntax stage k in 1..LastSyntax.
func DialectOf(k int) Dialect {
	switch {
	case k < FirstJSDoc || k > LastSyntax:
		panic("stage: DialectOf called with a non-syntax stage")
	case k < FirstClosure:
		return JSDoc
	case k < FirstJSDuck:
		return Closure
	case k < FirstTypeScript:
		return JSDuck
	default:
		return TypeScript
	}
}

// Stages that change behavior rather than add syntax (formal-plan.md 1.2).
const (
	Mode     = 42
	Deletion = 43
	Count    = Deletion
)

// IsMilestone reports whether k is in M = {k <= 40 | d(k) != d(k+1)} ∪ {41, 42, 43}.
func IsMilestone(k int) bool {
	if k >= LastSyntax {
		return k <= Count
	}
	return k >= FirstJSDoc && DialectOf(k) != DialectOf(k+1)
}
