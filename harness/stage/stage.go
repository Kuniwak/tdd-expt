// Package stage defines the stages of the experiment task (formal-plan.md 1.2,
// 1.8, appendix A.2).
package stage

import (
	_ "embed"
	"encoding/json"
)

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

// Dialects lists all dialects in order of appearance.
var Dialects = [...]Dialect{JSDoc, Closure, JSDuck, TypeScript}

// First returns the first stage of the dialect.
func (d Dialect) First() int {
	switch d {
	case JSDoc:
		return FirstJSDoc
	case Closure:
		return FirstClosure
	case JSDuck:
		return FirstJSDuck
	case TypeScript:
		return FirstTypeScript
	default:
		panic("stage: unknown dialect")
	}
}

// Active reports whether the dialect's oracle is in O_k (formal-plan.md 1.3).
func (d Dialect) Active(k int) bool {
	return k >= d.First()
}

// LastSyntax is the last stage that adds a syntax element.
const LastSyntax = 41

// DialectOf returns d(k) for a syntax stage k in 1..LastSyntax.
func DialectOf(k int) Dialect {
	if k < FirstJSDoc || k > LastSyntax {
		panic("stage: DialectOf called with a non-syntax stage")
	}
	d := JSDoc
	for _, e := range Dialects {
		if e.Active(k) {
			d = e
		}
	}
	return d
}

// Stages that change behavior rather than add syntax (formal-plan.md 1.2).
const (
	Mode     = 42
	Deletion = 43
	Count    = Deletion
)

// DeletedSyntax is the syntax stage whose element is removed at Deletion: the
// JSDuck union separated by "/" (formal-plan.md 1.2).
const DeletedSyntax = 31

// IsMilestone reports whether k is in M = {k <= 40 | d(k) != d(k+1)} ∪ {41, 42, 43}.
func IsMilestone(k int) bool {
	if k >= LastSyntax {
		return k <= Count
	}
	return k >= FirstJSDoc && DialectOf(k) != DialectOf(k+1)
}

// RequestType is the request style tau assigned to a pair (formal-plan.md 1.8).
type RequestType int

const (
	TypeA RequestType = iota
	TypeB
	TypeC
)

//go:embed requests.json
var requestsJSON []byte

type requestTable struct {
	Fixed  string         `json:"fixed"`
	Stages []requestEntry `json:"stages"`
	// CutMode is the request of the mode stage after a cut of
	// formal-plan.md 3.4, which names only the modes of the dialects left
	// (appendix A.4).
	CutMode requestEntry `json:"cut_mode"`
}

type requestEntry struct {
	Stage int    `json:"stage"`
	A     string `json:"a"`
	B     string `json:"b"`
	C     string `json:"c"`
	// Supplement follows the request of every type at the stage; it is not
	// counted in the length of a type (formal-plan.md 1.8).
	Supplement string `json:"supplement,omitempty"`
}

// text returns the request of the type with the supplement.
func (e requestEntry) text(tau RequestType) string {
	var body string
	switch tau {
	case TypeA:
		body = e.A
	case TypeB:
		body = e.B
	case TypeC:
		body = e.C
	default:
		panic("stage: unknown request type")
	}
	return body + e.Supplement
}

var requests = mustLoadRequests(requestsJSON)

func mustLoadRequests(data []byte) requestTable {
	var t requestTable
	if err := json.Unmarshal(data, &t); err != nil {
		panic("stage: invalid requests.json: " + err.Error())
	}
	for i, s := range t.Stages {
		if s.Stage != i+1 {
			panic("stage: requests.json is not ordered by stage")
		}
	}
	if len(t.Stages) != Count {
		panic("stage: requests.json does not cover all stages")
	}
	if t.CutMode.Stage != Mode || t.CutMode.A == "" || t.CutMode.B == "" || t.CutMode.C == "" {
		panic("stage: requests.json has no request of the mode stage after a cut")
	}
	return t
}

// Request returns q_{tau,k}, the full request sent at stage k (appendix A.2).
// The first stage is prefixed with the fixed sentence of formal-plan.md 1.8;
// a stage with a supplement has it appended, the same for every type.
func Request(tau RequestType, k int) string {
	if k < FirstJSDoc || k > Count {
		panic("stage: Request called with a stage out of range")
	}
	body := requests.Stages[k-1].text(tau)
	if k == FirstJSDoc {
		return requests.Fixed + body
	}
	return body
}

// ProjectNote introduces the existing project at the start of a new session
// in the pilot b (docs/pilot-b-plan.md, assumptions-goal2.md G54). It states
// the facts of the fixed sentence of stage 1 (formal-plan.md 1.8) for a
// parser that exists, as a user opening a new session would.
const ProjectNote = "このリポジトリは、TypeScript で書いた、JSDoc の型式を構文解析して構文木を返すパーサです。既存の JSDoc パーサは使わずに一から作っています。入口は `src/index.ts` から export している `parse(input: string)` で、構文エラーのときは例外を投げます。"

// Continuation returns the first message of a session that takes over an
// existing project at stage k > 1: ProjectNote followed by q_{tau,k}.
func Continuation(tau RequestType, k int) string {
	if k <= FirstJSDoc {
		panic("stage: Continuation called with stage 1, which starts a new project")
	}
	return ProjectNote + Request(tau, k)
}

//go:embed claude-md.txt
var instruction string

// Instruction returns the CLAUDE.md placed in the T group's working directory
// (appendix A.1). The C group gets none.
func Instruction() string {
	return instruction
}
