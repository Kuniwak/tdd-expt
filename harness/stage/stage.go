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
	Fixed  string `json:"fixed"`
	Stages []struct {
		Stage int    `json:"stage"`
		A     string `json:"a"`
		B     string `json:"b"`
		C     string `json:"c"`
	} `json:"stages"`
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
	return t
}

// Request returns q_{tau,k}, the full request sent at stage k (appendix A.2).
// The first stage is prefixed with the fixed sentence of formal-plan.md 1.8.
func Request(tau RequestType, k int) string {
	s := requests.Stages[k-1]
	var body string
	switch tau {
	case TypeA:
		body = s.A
	case TypeB:
		body = s.B
	case TypeC:
		body = s.C
	default:
		panic("stage: unknown request type")
	}
	if k == FirstJSDoc {
		return requests.Fixed + body
	}
	return body
}
