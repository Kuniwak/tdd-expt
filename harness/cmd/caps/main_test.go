package main

import (
	"math"
	"strings"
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

func TestWriteTable_shouldListTheCapsOfEveryStage(t *testing.T) {
	// setup: flat extrapolations of 1 dollar and 10 seconds; stage 1 of 2
	// dollars and 20 seconds; scale 2
	c := cost.Caps{Tok: cost.Extrapolation{}, Time: cost.Extrapolation{Intercept: math.Log(10)}, Scale: 2,
		Stage1: cost.Cost{Tok: 2, Time: 20 * time.Second}}
	var b strings.Builder

	// execute
	writeTable(&b, c, 43)

	// assert
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 44 || lines[0] != "stage\ttok\ttime" {
		t.Fatalf("want a header and 43 stages, got %d lines: %q", len(lines), lines[0])
	}
	for _, want := range []string{"1\t20\t200", "2\t10\t100", "19\t20\t200", "42\t60\t600"} {
		if !strings.Contains(b.String(), "\n"+want+"\n") {
			t.Errorf("want the line %q in\n%s", want, b.String())
		}
	}
}

func TestWithHumanTime_shouldAddTheSendBacksToTheSelectedStages(t *testing.T) {
	s := trial.Summary{Outcome: trial.TruncatedAt, Stage: 2, PerStage: map[int]cost.Cost{1: {Time: time.Minute}, 2: {Time: time.Minute}},
		SendBacks: map[int]int{1: 2, 2: 7}}

	// execute
	got := withHumanTime(calibrationStages, 2*time.Minute)(s)

	// assert
	if len(got) != 1 || got[1].Time != 5*time.Minute {
		t.Errorf("want stage 1 with 5 minutes, got %v", got)
	}
}
