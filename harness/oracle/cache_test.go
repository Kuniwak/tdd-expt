package oracle_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestCache_shouldAskEachInputOnce(t *testing.T) {
	// setup
	calls := 0
	asks := oracle.Fixed(requirement.Verdicts{stage.JSDoc: true})
	ask := asks[stage.JSDoc]
	asks[stage.JSDoc] = func(s string) (bool, error) { calls++; return ask(s) }
	cache := oracle.NewCache()
	cache.Put("seen", requirement.Verdicts{stage.TypeScript: true})
	judge := cache.Judge(asks)

	// execute
	seen, _ := judge("seen")
	first, _ := judge("new")
	second, _ := judge("new")

	// assert
	if seen != (requirement.Verdicts{stage.TypeScript: true}) || first != second || calls != 1 {
		t.Errorf("want the stored verdict and one call for the new input, got %v, %v, %v after %d calls", seen, first, second, calls)
	}
}
