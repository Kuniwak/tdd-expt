package missing_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/missing"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestCount_shouldCountTheResidualForATrialThatPassedTheLastStageOfItsPlan(t *testing.T) {
	// setup: the JSDuck cut ends at the mode stage 42
	p := stage.PlanOf(stage.CutTypeScriptAndJSDuck)
	plan := map[string]string{stage.PlanFile: string(p.Format())}

	// execute
	got, err := missing.Count(record(t, t.TempDir(), p.Stages(), plan))

	// assert
	if err != nil || got.Residual != (missing.ResidualCounts{Eligible: 1, NoRow: 1}) {
		t.Errorf("want the residual missing, got %+v, %v", got.Residual, err)
	}
	got, _ = missing.Count(record(t, t.TempDir(), p.Stages(), map[string]string{stage.PlanFile: plan[stage.PlanFile],
		"residual.tsv": stageEndHeader + "42\t2000\t3\t0.0015\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t0\t0\n"}))
	if got.Residual != (missing.ResidualCounts{Eligible: 1, Measured: 1}) {
		t.Errorf("want the residual measured, got %+v", got.Residual)
	}
}

func TestCount_shouldFailOnABadPlan(t *testing.T) {
	// execute
	_, err := missing.Count(record(t, t.TempDir(), []int{1}, map[string]string{stage.PlanFile: "1 2"}))

	// assert
	if err == nil {
		t.Error("want an error")
	}
}
