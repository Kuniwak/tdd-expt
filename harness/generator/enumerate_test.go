package generator_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

func TestEnumerate_shouldListEveryTreeOfAStage(t *testing.T) {
	// setup
	got := map[string]bool{}

	// execute: at stage 3, a tree of target size 3 is a union of two names,
	// a namepath, or a name (the generator may fall short of the size).
	generator.Enumerate(3, 3, 2, func(n *generator.Node) { got[n.Print(generator.Compact)] = true })

	// assert
	want := map[string]bool{"a": true, "a|a": true, "a.a": true, "a.a.a": true}
	if len(got) != len(want) {
		t.Errorf("want %v, got %v", want, got)
	}
	for s := range want {
		if !got[s] {
			t.Errorf("missing %q in %v", s, got)
		}
	}
}
