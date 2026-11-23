package dataset_test

import (
	"math"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func TestRowsWith_shouldNumberTheStagesInTheOrderThePlanRunsThem(t *testing.T) {
	// setup: a trial of the TypeScript cut truncated at the deletion stage
	// 43, the 34th; its stage-end rates and send-backs keep the stage's
	// number of the record (G75).
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: stage.Deletion, PerStage: map[int]cost.Cost{
		32: {Tok: 32, Time: time.Second}, stage.Mode: {Tok: 42, Time: time.Second}, stage.Deletion: {Tok: 43, Time: time.Second}},
		SendBacks: map[int]int{stage.Mode: 5}}
	x := dataset.Extra{Plan: stage.PlanOf(stage.CutTypeScript), Residual: math.NaN(),
		StageEnd: map[int]dataset.Quality{stage.Mode: {Q: 0.5, QOld: 0.25}}}

	// execute
	rows := dataset.RowsWith("1001", "a", "T", s, x)

	// assert
	want := map[int]struct {
		cost      float64
		cens      bool
		sendBacks int
		q         float64
	}{32: {32, false, 0, math.NaN()}, 33: {42, false, 5, 0.5}, 34: {43, true, 0, math.NaN()}}
	if len(rows) != 2*len(want) {
		t.Fatalf("want %d rows, got %d", 2*len(want), len(rows))
	}
	for _, r := range rows {
		w, ok := want[r.Stage]
		if !ok {
			t.Fatalf("unexpected stage %d", r.Stage)
		}
		if r.Reached != 34 || r.Cens != w.cens || r.SendBacks != w.sendBacks || r.Metric == "tok" && r.Cost != w.cost ||
			!(r.Q == w.q || math.IsNaN(r.Q) && math.IsNaN(w.q)) {
			t.Errorf("stage %d: unexpected row %+v", r.Stage, r)
		}
	}
}
