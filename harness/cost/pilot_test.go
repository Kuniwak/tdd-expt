package cost_test

import (
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestPilotCaps_shouldFitThePooledMedians(t *testing.T) {
	// setup: three trials; medians are 2 dollars and 2 seconds at every stage 2..5 (stage 5 is ignored, G22)
	var trials []map[int]cost.Cost
	for _, v := range []float64{1, 2, 9} {
		m := map[int]cost.Cost{1: {Tok: 100, Time: 100 * time.Second}}
		for j := 2; j <= 5; j++ {
			m[j] = cost.Cost{Tok: v, Time: time.Duration(v * float64(time.Second))}
		}
		trials = append(trials, m)
	}

	// execute
	caps := cost.PilotCaps(trials)

	// assert: flat at 2; B_4 = 10 (stage 1 is ignored)
	if math.Abs(caps.TokCap(4)-10) > 1e-9 || math.Abs(caps.TimeCap(4).Seconds()-10) > 1e-6 {
		t.Errorf("want caps 10 at stage 4, got %v and %v", caps.TokCap(4), caps.TimeCap(4))
	}
}

func TestPilotCaps_shouldCapStageOneAtFiveTimesItsPooledMedian(t *testing.T) {
	// setup: stage 1 includes the environment's setup and is left out of the
	// fit (plan 1.11); its cap comes from its own pooled median (G34).
	var trials []map[int]cost.Cost
	for _, v := range []float64{1, 2, 9} {
		m := map[int]cost.Cost{1: {Tok: 10 * v, Time: time.Duration(10 * v * float64(time.Second))}}
		for j := 2; j <= 4; j++ {
			m[j] = cost.Cost{Tok: 1, Time: time.Second}
		}
		trials = append(trials, m)
	}

	// execute
	caps := cost.PilotCaps(trials)
	caps.Scale = 2

	// assert: median 20, times 5, times the scale 2
	if math.Abs(caps.TokCap(1)-200) > 1e-9 || math.Abs(caps.TimeCap(1).Seconds()-200) > 1e-6 {
		t.Errorf("want caps 200 at stage 1, got %v and %v", caps.TokCap(1), caps.TimeCap(1))
	}
}
