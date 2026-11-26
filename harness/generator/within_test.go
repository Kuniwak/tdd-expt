package generator_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/generator"
)

func TestRecognizeWithin_shouldGiveUpOnAnInputItCannotRecognizeInTime(t *testing.T) {
	// setup: a test of the fixed agent passed parse 30,001 characters of
	// nested nullables, which Recognize did not finish in 7 hours (DR-128,
	// addendum)
	x := strings.Repeat("?", 30000) + "T"
	start := time.Now()

	// execute
	_, _, ok := generator.RecognizeWithin(x, 200*time.Millisecond)

	// assert
	if ok || time.Since(start) > 5*time.Second {
		t.Errorf("want to give up soon after the limit, got ok %v after %v", ok, time.Since(start))
	}
}

func TestRecognizeWithin_shouldAgreeWithRecognizeWithinTheLimit(t *testing.T) {
	for _, x := range []string{"number", "?string", "Array.<number>", "!!"} {
		// execute
		wantUse, wantIn := generator.Recognize(x)
		use, in, ok := generator.RecognizeWithin(x, time.Minute)

		// assert
		if !ok || in != wantIn || !slices.Equal(use, wantUse) {
			t.Errorf("%q: want %v, %v; got %v, %v (ok %v)", x, wantUse, wantIn, use, in, ok)
		}
	}
}
