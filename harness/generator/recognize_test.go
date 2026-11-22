package generator_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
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
