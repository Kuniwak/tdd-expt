package generator

import (
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

type derivation struct {
	in string
	u  []requirement.Element
}

func stream(ds []derivation) func(visit func(string, []requirement.Element)) {
	return func(visit func(string, []requirement.Element)) {
		for _, d := range ds {
			visit(d.in, d.u)
		}
	}
}

func TestFindAmbiguitiesOnDisk_shouldMatchTheInMemorySearch(t *testing.T) {
	// setup: "b" is ambiguous; "a" and "c" repeat one use set. The constant
	// hash puts every string in one bucket and makes them all collide.
	ds := []derivation{
		{"a", []requirement.Element{1}},
		{"b", []requirement.Element{1}},
		{"a", []requirement.Element{1}},
		{"c", []requirement.Element{2}},
		{"b", []requirement.Element{1, 2}},
		{"c", []requirement.Element{2}},
	}
	for name, hash := range map[string]func(string) uint64{
		"fnv":      fingerprint,
		"collides": func(string) uint64 { return 7 },
	} {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := findAmbiguitiesOnDisk(stream(ds), t.TempDir(), 4, hash)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			want := collectAmbiguities(stream(ds), func(string) bool { return true })
			if len(got) != 1 || got[0].Input != "b" || !slices.EqualFunc(got[0].Uses, want[0].Uses, slices.Equal) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestFindAmbiguitiesOnDisk_shouldMatchTheInMemorySearchOfTheGenerator(t *testing.T) {
	// execute
	got, err := FindAmbiguitiesOnDisk(42, 3, t.TempDir())

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if want := FindAmbiguities(42, 3); len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDerivations_shouldVisitEveryTreeUpToTheSizeInBothStyles(t *testing.T) {
	// setup: 21 trees of size 1 and 384 of size 2 at stage 42 (measured).
	n := 0

	// execute
	derivations(42, 2)(func(string, []requirement.Element) { n++ })

	// assert
	if want := 2 * (21 + 384); n != want {
		t.Errorf("visited %d derivations, want %d", n, want)
	}
}
