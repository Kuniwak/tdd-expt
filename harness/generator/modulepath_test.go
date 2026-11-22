package generator

import (
	"math/rand/v2"
	"regexp"
	"testing"
)

func TestEndsWithModulePath_shouldMatchTheRegularExpression(t *testing.T) {
	// The check replaced the regular expression module:[A-Za-z0-9_/]*$ and
	// must decide every string alike.
	re := regexp.MustCompile(`module:[A-Za-z0-9_/]*$`)
	pieces := []string{"module:", "modul", "e:", ":", "/", "a", "Z", "9", "_", "!", "|", " ", "~", ".", "-"}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 20000; i++ {
		s := ""
		for range rng.IntN(7) {
			s += pieces[rng.IntN(len(pieces))]
		}

		// execute
		got := endsWithModulePath(s)

		// assert
		if want := re.MatchString(s); got != want {
			t.Fatalf("%q: want %v, got %v", s, want, got)
		}
	}
}
