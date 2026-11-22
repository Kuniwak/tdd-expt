package generator_test

import (
	"os"
	"strconv"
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
	// HARNESS_ENUM_SIZE runs the slow enumeration of a larger size once
	// (assumption A7: size 6).
	if n, err := strconv.Atoi(os.Getenv("HARNESS_ENUM_SIZE")); err == nil {
		maxSize = n
	}

	// execute: stage 42 allows every element, including the "/" union.
	got := generator.FindAmbiguities(stage.Mode, maxSize)

	// assert
	for _, a := range got {
		t.Errorf("%q has use sets %v", a.Input, a.Uses)
	}
}
