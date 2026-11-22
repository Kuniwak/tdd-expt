package main

import (
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func TestCalibrationStages_shouldLeaveOutTheStageACalibrationTrialStoppedAt(t *testing.T) {
	// setup: stopped at stage 42 by the pilot's send-back limit, which the
	// main experiment does not have; stage 42's cost is a lower bound of an
	// unfinished stage (assumption G34).
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 42, PerStage: map[int]cost.Cost{41: {Tok: 1, Time: time.Second}, 42: {Tok: 99}}}

	// execute
	got := calibrationStages(s)

	// assert
	if _, ok := got[42]; ok || len(got) != 1 {
		t.Errorf("want only stage 41, got %v", got)
	}
}

func TestCalibrationStages_shouldKeepEveryStageOfACompletedTrial(t *testing.T) {
	// setup
	s := trial.Summary{Outcome: trial.Completed, Stage: 43, PerStage: map[int]cost.Cost{42: {Tok: 1}, 43: {Tok: 2}}}

	// execute
	got := calibrationStages(s)

	// assert
	if len(got) != 2 {
		t.Errorf("want both stages, got %v", got)
	}
}
