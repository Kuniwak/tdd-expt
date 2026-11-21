package generator

import (
	"math/rand/v2"
	"slices"
)

// MutationAlphabet holds the characters inserted or substituted by Mutate
// (formal-plan.md 1.5 requirement 3, DR-085): symbols of the grammar, symbols
// outside it, the space, digits, and full-width symbols. It has no letters,
// kanji, or kana, which would mostly leave identifiers valid.
var MutationAlphabet = []rune("|()<>.,:?!=*{}[]/\"'#~;@&% 0123456789｜（）＜＞，：　")

// Mutation is one of the four typo-like edits.
type Mutation int

const (
	Delete Mutation = iota
	Insert
	Replace
	Transpose
)

// Mutate applies one random edit to s: deleting a character, inserting or
// replacing one with a character of MutationAlphabet, or swapping two adjacent
// characters. Edits that leave s unchanged are drawn again; s must have at
// least two characters, or one for edits other than Transpose.
func Mutate(rng *rand.Rand, s string) string {
	rs := []rune(s)
	for {
		m := Mutation(rng.IntN(4))
		if out, ok := apply(rng, rs, m); ok && out != s {
			return out
		}
	}
}

func apply(rng *rand.Rand, rs []rune, m Mutation) (string, bool) {
	n := len(rs)
	switch m {
	case Delete:
		if n == 0 {
			return "", false
		}
		i := rng.IntN(n)
		return string(slices.Delete(slices.Clone(rs), i, i+1)), true
	case Insert:
		i := rng.IntN(n + 1)
		return string(slices.Insert(slices.Clone(rs), i, MutationAlphabet[rng.IntN(len(MutationAlphabet))])), true
	case Replace:
		if n == 0 {
			return "", false
		}
		out := slices.Clone(rs)
		out[rng.IntN(n)] = MutationAlphabet[rng.IntN(len(MutationAlphabet))]
		return string(out), true
	case Transpose:
		if n < 2 {
			return "", false
		}
		out := slices.Clone(rs)
		i := rng.IntN(n - 1)
		out[i], out[i+1] = out[i+1], out[i]
		return string(out), true
	}
	panic("generator: unknown mutation")
}
