package generator

import (
	_ "embed"
	"encoding/csv"
	"fmt"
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

// reserved are words that start other syntax elements. The generator draws
// them as identifiers only through reservedNames, with the probability
// measured from the fixtures of appendix C (assumptions-goal2.md G46). The
// lowercase "function" is never drawn: it is the bare function type of
// FunctionNameStage, and as an identifier it would give the string "function"
// two derivations with incomparable use sets, {1} and {35} (DR-089).
var reserved = []string{"typeof", "import", "new", "this", "module", "external", "event", "function"}

//go:embed distribution/reserved.tsv
var reservedTSV string

// reservedName is a reserved word with the probability of drawing it as an
// identifier.
type reservedName struct {
	word   string
	weight float64
}

// reservedNames are the reserved words drawn as identifiers, from
// distribution/reserved.tsv (reserved.cjs, summarize_reserved.py). A word
// that never appears as a name in the fixtures is not listed, and not drawn.
var reservedNames = mustParseReserved(reservedTSV)

func mustParseReserved(tsv string) []reservedName {
	r := csv.NewReader(strings.NewReader(tsv))
	r.Comma = '\t'
	records, err := r.ReadAll()
	if err != nil || len(records) < 1 || strings.Join(records[0], ",") != "word,weight" {
		panic("generator: reserved.tsv needs the header word, weight")
	}
	var out []reservedName
	for _, rec := range records[1:] {
		w, err := strconv.ParseFloat(rec[1], 64)
		if err != nil || w <= 0 || !slices.Contains(reserved, rec[0]) || rec[0] == "function" {
			panic(fmt.Sprintf("generator: malformed reserved.tsv row %v", rec))
		}
		out = append(out, reservedName{word: rec[0], weight: w})
	}
	return out
}

// drawnAsName reports whether the generator may draw the reserved word s as
// an identifier.
func drawnAsName(s string) bool {
	return slices.ContainsFunc(reservedNames, func(r reservedName) bool { return r.word == s })
}

func (g *generation) identifier() string {
	if g.identifiers != nil {
		return g.identifiers[g.intN(len(g.identifiers))]
	}
	if g.minimalTexts {
		return "a"
	}
	if w, ok := g.reservedName(); ok {
		return w
	}
	for {
		n := 1 + g.intN(maxIdentLen)
		var b strings.Builder
		b.WriteByte(identFirst[g.intN(len(identFirst))])
		for i := 1; i < n; i++ {
			b.WriteByte(identRest[g.intN(len(identRest))])
		}
		s := b.String()
		if slices.Contains(reserved, s) {
			g.retry()
			continue
		}
		return s
	}
}

// reservedScale is the resolution of the probability of drawing a reserved
// word, drawn through intN so that every choice goes through it.
const reservedScale = 1_000_000_000

// reservedName draws whether the identifier is a reserved word, and which.
func (g *generation) reservedName() (string, bool) {
	u := float64(g.intN(reservedScale)) / reservedScale
	for _, r := range reservedNames {
		if u < r.weight {
			return r.word, true
		}
		u -= r.weight
	}
	return "", false
}

// methodName returns the name of a method signature. It is drawn again while
// it is "new": "{new(): a}" would read as both a method named new {39} and a
// construct signature {40} (assumptions-goal2.md G46).
func (g *generation) methodName() string {
	for {
		s := g.identifier()
		if s != "new" {
			return s
		}
		g.retry()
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
