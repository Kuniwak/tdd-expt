package dataset_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func TestRows_shouldCensorOnlyTheTruncatedStage(t *testing.T) {
	// setup
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 3, PerStage: map[int]cost.Cost{
		1: {Tok: 1, Time: time.Second}, 2: {Tok: 2, Time: 2 * time.Second}, 3: {Tok: 3, Time: 3 * time.Second}}}

	// execute
	rows := dataset.Rows("7", "b", "T", s)

	// assert
	if len(rows) != 6 {
		t.Fatalf("want 6 rows, got %d", len(rows))
	}
	for _, r := range rows {
		if r.Cens != (r.Stage == 3) || r.Group != 1 || r.Trial != "7-T" || r.Type != "b" {
			t.Errorf("unexpected row %+v", r)
		}
		want := float64(r.Stage)
		if r.Cost != want {
			t.Errorf("stage %d %s: want %v, got %v", r.Stage, r.Metric, want, r.Cost)
		}
	}
}

func TestRows_shouldNotCensorACompletedTrial(t *testing.T) {
	// setup
	s := trial.Summary{Outcome: trial.Completed, Stage: 2, PerStage: map[int]cost.Cost{1: {Tok: 1}, 2: {Tok: 2}}}

	// execute
	rows := dataset.Rows("1", "a", "C", s)

	// assert
	for _, r := range rows {
		if r.Cens || r.Group != 0 {
			t.Errorf("unexpected row %+v", r)
		}
	}
}

func TestReadDone(t *testing.T) {
	// execute
	got, err := dataset.ReadDone(strings.NewReader("1 a attempt1\n2 c attempt2\n"))

	// assert
	if err != nil || len(got) != 2 || got[1] != (dataset.Accepted{Pair: "2", Type: "c", Attempt: "attempt2"}) {
		t.Errorf("got %+v, %v", got, err)
	}
}
