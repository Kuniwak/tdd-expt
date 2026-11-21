package generator_test

import (
	"math/rand/v2"
	"testing"
	"unicode/utf8"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"pgregory.net/rapid"
)

// editDistance is the optimal string alignment distance in runes, which
// counts an adjacent transposition as one edit.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	d := make([][]int, len(x)+1)
	for i := range d {
		d[i] = make([]int, len(y)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(x); i++ {
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(x)][len(y)]
}

func TestMutate_shouldMakeExactlyOneTypo(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// setup
		s := rapid.StringMatching(`[a-z|().<>]{2,12}`).Draw(t, "s")
		rng := rand.New(rand.NewPCG(rapid.Uint64().Draw(t, "seed"), 0))

		// execute
		got := generator.Mutate(rng, s)

		// assert
		if editDistance(s, got) != 1 || !utf8.ValidString(got) {
			t.Fatalf("%q -> %q is not one edit", s, got)
		}
	})
}

func TestMutationAlphabet_shouldHaveNoLetters(t *testing.T) {
	for _, r := range generator.MutationAlphabet {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= 0x3040 && r <= 0x30ff || r >= 0x4e00 && r <= 0x9fff {
			t.Errorf("letter %q in the alphabet", r)
		}
	}
}
