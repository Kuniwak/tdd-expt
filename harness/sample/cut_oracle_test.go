package sample_test

import (
	"math/rand/v2"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestDrawIn_theModeAndDeletionStagesAfterACutWithTheRealOracles(t *testing.T) {
	// setup
	asks := startOracles(t)

	for name, p := range cutPlans {
		for _, k := range p.Stages()[p.Position(stage.Mode)-1:] {
			t.Run(name+"/"+stageName(k), func(t *testing.T) {
				// execute
				cases, rep, err := sample.DrawIn(p, rand.New(rand.NewPCG(uint64(k), 9)), k, protocol.Milestone, asks)

				// assert
				if err != nil {
					t.Fatal(err)
				}
				if rep.Filled > 0 {
					t.Errorf("filled %d invalid slots", rep.Filled)
				}
				checkCutSample(t, p, k, cases, asks)
			})
		}
	}
}
