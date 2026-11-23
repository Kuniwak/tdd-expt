package generator_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestRecognize_shouldRecoverUseOfGeneratedInputs(t *testing.T) {
	// Completeness on the generator's own outputs: every generated input is
	// recognized, with the use(x) of the tree that produced it.
	rng := rand.New(rand.NewPCG(7, 11))
	for i := 0; i < 3000; i++ {
		k := 1 + rng.IntN(43)
		size, depth := 1+rng.IntN(8), 1+rng.IntN(5)
		tree := generator.Generate(rng, k, size, depth)
		for _, s := range []generator.Style{generator.Compact, generator.Spaced} {
			x := tree.Print(s)

			// execute
			use, ok := generator.Recognize(x)

			// assert
			if !ok {
				t.Fatalf("want %q (stage %d) recognized", x, k)
			}
			if !slices.Equal(use, tree.Use()) {
				t.Fatalf("%q: want use %v, got %v", x, tree.Use(), use)
			}
		}
	}
}

func TestRecognize(t *testing.T) {
	testCases := map[string]struct {
		input string
		ok    bool
		use   []requirement.Element
	}{
		"name":                       {input: "string", ok: true, use: []requirement.Element{1}},
		"dot application spaced":     {input: "Array.<string, number>", ok: true, use: []requirement.Element{1, 5}},
		"union compact":              {input: "a|b", ok: true, use: []requirement.Element{1, 3}},
		"record with optional field": {input: "{a?: b}", ok: true, use: []requirement.Element{1, 7, 37}},
		"function with return":       {input: "function(this:a, b): c", ok: true, use: []requirement.Element{1, 23, 24, 25}},
		"identifier too long":        {input: "abcdefghi", ok: false},
		"mixed spacing":              {input: "Array.<a,b> | c", ok: false},
		"reserved word as a name":    {input: "this", ok: true, use: []requirement.Element{1}},
		"reserved word as a key":     {input: "{new: typeof}", ok: true, use: []requirement.Element{1, 7}},
		"reserved word never drawn":  {input: "import", ok: false},
		"function as a name":         {input: "{function: a}", ok: false},
		"new is no method name":      {input: "{new(): a}", ok: true, use: []requirement.Element{1, 7, 40}},
		"syntax error":               {input: "Array.<", ok: false},
		"empty":                      {input: "", ok: false},
		"leading zero":               {input: "01", ok: false},
		"unknown alone":              {input: "?", ok: true, use: []requirement.Element{28}},
		// Long "/" unions whose first operands could also read as one module
		// path: the trees that split "module:a/a/a" into operands are not in
		// the language, and must not crowd out the tree that is.
		"module path then slash operands": {input: "module:a/a/a?/a/a", ok: true, use: []requirement.Element{1, 15, 21, 31}},
		"generated long slash union 1":    {input: "module:f3FX7pq2/iQZtaS7Q/x0MYP!/event:event/event:y15aeijm", ok: true, use: []requirement.Element{15, 17, 22, 31}},
		"generated long slash union 2":    {input: "?/module:event/N.event:Gc/external:nNlREi/module:HkC3/kZ8t6k/v8", ok: true, use: []requirement.Element{2, 15, 16, 17, 28, 31}},
		// The search skips spans by brackets, commas, and separators at
		// their depth; "<" and the ">" of "=>" are no brackets for it.
		"union inside an application":  {input: "A<a|b>|c", ok: true, use: []requirement.Element{1, 3, 20}},
		"arrow inside an application":  {input: "A<()=>a|b>", ok: true, use: []requirement.Element{1, 3, 20, 34}},
		"optional before a closing >":  {input: "A<(a)=>", ok: true, use: []requirement.Element{1, 4, 12, 20}},
		"arrow returning a union":      {input: "?()=>a|b", ok: true, use: []requirement.Element{1, 3, 9, 34}},
		"return type with a slash":     {input: "function():a/b", ok: true, use: []requirement.Element{1, 23, 24, 31}},
		"slash union inside dot apply": {input: "A.<a/b, c>/d", ok: true, use: []requirement.Element{1, 5, 31}},
		"parameters before a union":    {input: "(a: b, c: d) => e | f", ok: true, use: []requirement.Element{1, 3, 34}},
		"comma outside brackets":       {input: "a,b", ok: false},
		"unbalanced parenthesis":       {input: "(a|b", ok: false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			use, ok := generator.Recognize(tc.input)

			// assert
			if ok != tc.ok || (ok && !slices.Equal(use, tc.use)) {
				t.Errorf("want (%v, %v), got (%v, %v)", tc.use, tc.ok, use, ok)
			}
		})
	}
}

func TestRecognize_shouldRecoverLongUnionsWithModulePaths(t *testing.T) {
	// Completeness where the search has the most readings to sort out: "|" and
	// "/" unions of many operands, with module paths whose "/" could also
	// separate operands, nested unions that print alike, and modifiers that
	// close a module path before the next "/".
	rng := rand.New(rand.NewPCG(13, 17))
	for i := 0; i < 1000; i++ {
		k := generator.FunctionNameStage + rng.IntN(stage.Mode-generator.FunctionNameStage+1)
		tree := longUnion(rng, k, 1)
		if !generator.InLanguage(tree) {
			t.Fatalf("setup: %q is not in the language", tree.Print(generator.Compact))
		}
		for _, s := range []generator.Style{generator.Compact, generator.Spaced} {
			x := tree.Print(s)

			// execute
			use, ok := generator.Recognize(x)

			// assert
			if !ok || !slices.Equal(use, tree.Use()) {
				t.Fatalf("%q: want %v, got %v %v", x, tree.Use(), use, ok)
			}
		}
	}
}

// longUnion builds a "|" or "/" union of 2 to 9 operands at stage k. An
// operand is a module path (bare, or closed by a modifier or a member), a
// generated tree, or, up to nesting levels deep, another long union. A
// non-last "/" operand that the language forbids there is parenthesized.
func longUnion(rng *rand.Rand, k, nesting int) *generator.Node {
	kind := generator.SlashUnion
	if rng.IntN(3) == 0 {
		kind = generator.Union
	}
	m := 2 + rng.IntN(8)
	u := n(kind, "")
	for j := 0; j < m; j++ {
		var op *generator.Node
		switch c := rng.IntN(6); {
		case c == 0 && nesting > 0:
			op = longUnion(rng, k, nesting-1)
		case c <= 2:
			op = modulePath(rng)
			switch rng.IntN(5) {
			case 0:
				op = n(generator.PostfixNonNull, "", op)
			case 1:
				op = n(generator.PostfixNullable, "", op)
			case 2:
				op = n(generator.InnerMember, "", op, name("a"))
			case 3:
				op = n(generator.ArrayPostfix, "", op)
			}
		default:
			op = generator.Generate(rng, k, 1+rng.IntN(4), 1+rng.IntN(3))
		}
		u.Children = append(u.Children, op)
	}
	if kind == generator.SlashUnion {
		for j, op := range u.Children[:m-1] {
			if !generator.InLanguage(n(generator.SlashUnion, "", op, name("a"))) {
				u.Children[j] = n(generator.Paren, "", op)
			}
		}
	}
	return u
}

func modulePath(rng *rand.Rand) *generator.Node {
	segs := []string{"a", "b", "module", "event", "c1"}
	path := segs[rng.IntN(len(segs))]
	for range rng.IntN(3) {
		path += "/" + segs[rng.IntN(len(segs))]
	}
	return n(generator.Module, path)
}
