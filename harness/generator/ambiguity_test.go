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
	// (assumption A7: size 6), whose strings do not fit in memory.
	find := func() []generator.Ambiguity { return generator.FindAmbiguities(stage.Mode, maxSize) }
	if n, err := strconv.Atoi(os.Getenv("HARNESS_ENUM_SIZE")); err == nil {
		maxSize = n
		find = func() []generator.Ambiguity {
			got, err := generator.FindAmbiguitiesOnDisk(stage.Mode, maxSize, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
	}

	// execute: stage 42 allows every element, including the "/" union.
	got := find()

	// assert
	for _, a := range got {
		t.Errorf("%q has use sets %v", a.Input, a.Uses)
	}
}

// The enumeration above fixes identifiers to "a", so it cannot see a reserved
// word read as another syntax element. This one draws every identifier from
// "a" and the reserved words other than "function" (assumptions-goal2.md G46).
func TestGenerator_shouldDefineUseUniquelyWithReservedNames(t *testing.T) {
	// setup
	maxSize := 4
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		maxSize = 3
	}

	// execute
	got := generator.FindReservedAmbiguities(stage.Mode, maxSize)

	// assert
	for _, a := range got {
		t.Errorf("%q has use sets %v", a.Input, a.Uses)
	}
}
