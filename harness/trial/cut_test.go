package trial_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func TestRun_shouldRunTheStagesOfACutPlan(t *testing.T) {
	for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		t.Run(c.String(), func(t *testing.T) {
			// setup
			p := stage.PlanOf(c)
			f := &fake{}
			cfg := f.config(never)
			cfg.Plan, cfg.LastStage = p, p.Last()
			var scored []int
			score := cfg.Score
			cfg.Score = func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
				scored = append(scored, k)
				return score(k, scope, n)
			}

			// execute
			sum, err := cfg.Run()

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(scored, p.Stages()) {
				t.Errorf("want the stages %v scored, got %v", p.Stages(), scored)
			}
			if sum.Outcome != trial.Completed || sum.Stage != p.Last() {
				t.Errorf("want completed at %d, got %+v", p.Last(), sum)
			}
			if i := slices.Index(p.Stages(), stage.Mode); f.messages[i] != p.Request(stage.TypeA, stage.Mode) {
				t.Errorf("want the plan's request at the mode stage, got %q", f.messages[i])
			}
		})
	}
}
