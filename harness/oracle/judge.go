package oracle

import (
	"fmt"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Asks holds the oracle of each dialect.
type Asks [len(stage.Dialects)]Ask

// Judge asks every oracle about the input.
func (a Asks) Judge(input string) (requirement.Verdicts, error) {
	var v requirement.Verdicts
	for _, d := range stage.Dialects {
		accepted, err := a[d](input)
		if err != nil {
			return requirement.Verdicts{}, fmt.Errorf("oracle of dialect %d: %w", d, err)
		}
		v[d] = accepted
	}
	return v, nil
}

// Fixed returns oracles that give the same verdicts for every input, for
// testing code that consumes verdicts.
func Fixed(v requirement.Verdicts) Asks {
	var a Asks
	for _, d := range stage.Dialects {
		accepted := v[d]
		a[d] = func(string) (bool, error) { return accepted, nil }
	}
	return a
}
