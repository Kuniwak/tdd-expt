package generator_test

import (
	"os"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// formal-plan.md 1.5 requirement 6: use(x) is minimal and unique for every
// string the generator produces, checked by bounded enumeration (DR-085).
func TestGenerator_shouldDefineUseUniquely(t *testing.T) {
	// setup
	maxSize := 5
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		maxSize = 4
	}

	// execute: stage 42 allows every element, including the "/" union.
	got := generator.FindAmbiguities(stage.Mode, maxSize)

	// assert
	for _, a := range got {
		t.Errorf("%q has use sets %v", a.Input, a.Uses)
	}
}
