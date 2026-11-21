package generator

import (
	"slices"
	"strconv"
	"strings"
)

const (
	identFirst = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_"
	identRest  = identFirst + "0123456789"
	// quotedChars may appear inside a quoted member name or a string literal.
	// They exclude '"' and '\' (escapes are separate) and '*' and '/' (so that
	// no input contains "*/", DR-087).
	quotedChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-#. "
	maxIdentLen = 8
)

// FunctionNameStage introduces the bare "function" (formal-plan.md 1.5).
const FunctionNameStage = 35

// reserved are identifiers the generator never produces: words that start
// other syntax elements. "function" and "Function" are allowed only from
// FunctionNameStage on, as catharsis reads them as function types
// (formal-plan.md 1.5).
var reserved = []string{"typeof", "import", "new", "this", "module", "external", "event"}

func (g *generation) identifier() string {
	if g.minimalTexts {
		return "a"
	}
	for {
		n := 1 + g.intN(maxIdentLen)
		var b strings.Builder
		b.WriteByte(identFirst[g.intN(len(identFirst))])
		for i := 1; i < n; i++ {
			b.WriteByte(identRest[g.intN(len(identRest))])
		}
		s := b.String()
		if slices.Contains(reserved, s) || (s == "function" || s == "Function") && g.stage < FunctionNameStage {
			g.retry()
			continue
		}
		return s
	}
}

// path returns 1 to 3 identifiers joined by "/", prefixed with "./" for an
// import path.
func (g *generation) path(relative bool) string {
	n := 1 + g.intN(3)
	if g.minimalTexts {
		n = 1 + g.intN(2)
	}
	segs := make([]string, n)
	for i := range segs {
		segs[i] = g.identifier()
	}
	p := strings.Join(segs, "/")
	if relative {
		return "./" + p
	}
	return p
}

// quotedText returns the content of a quoted member name or a string literal.
// A member name may contain escapes once escapes are introduced.
func (g *generation) quotedText(member bool) string {
	escapes := member && escapeElement.Introduced(g.stage)
	if g.minimalTexts {
		if escapes && g.intN(2) == 1 {
			return `\\`
		}
		return "a"
	}
	n := 1 + g.intN(maxIdentLen)
	var b strings.Builder
	for i := 0; i < n; i++ {
		if escapes && g.intN(4) == 0 {
			b.WriteString([]string{`\"`, `\\`}[g.intN(2)])
			continue
		}
		b.WriteByte(quotedChars[g.intN(len(quotedChars))])
	}
	return b.String()
}

// number returns a non-negative integer without leading zeros.
func (g *generation) number() string {
	if g.minimalTexts {
		return "1"
	}
	return strconv.Itoa(g.intN(1000))
}
