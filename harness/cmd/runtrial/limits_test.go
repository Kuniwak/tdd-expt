package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

func TestLimits_shouldStopACalibrationTrialAt72Hours(t *testing.T) {
	// setup
	r := &run{phase: "calibration"}

	// assert
	if r.truncated(4, cost.Cost{}, 9*time.Hour, 0) {
		t.Errorf("a calibration trial must not stop at 9 hours")
	}
	if !r.truncated(4, cost.Cost{}, 72*time.Hour, 0) || !r.truncated(4, cost.Cost{}, time.Hour, 100) {
		t.Errorf("a calibration trial stops at 72 hours or 100 send-backs")
	}
	if r.timeLeft(4, cost.Cost{}, 70*time.Hour) != 2*time.Hour {
		t.Errorf("want 2 hours left, got %v", r.timeLeft(4, cost.Cost{}, 70*time.Hour))
	}
	if !math.IsInf(r.tokLeft(4, cost.Cost{Tok: 1e9}), 1) {
		t.Errorf("a calibration trial has no token cap")
	}
}

func TestLimits_shouldStopAPilotTrialAt8Hours(t *testing.T) {
	// setup
	r := &run{phase: "pilot"}

	// assert
	if !r.truncated(4, cost.Cost{}, 8*time.Hour, 0) || r.truncated(4, cost.Cost{}, 7*time.Hour, 99) {
		t.Errorf("a pilot trial stops at 8 hours or 100 send-backs")
	}
}

func TestLimits_shouldApplyTheCapsInTheMainExperiment(t *testing.T) {
	// setup: c^_k = 1 dollar and 1 second at every stage, scale 2: B_4 = 10, B_19 = 20.
	r := &run{phase: "main", caps: &cost.Caps{Scale: 2}}

	// assert
	if r.truncated(4, cost.Cost{Tok: 9.9, Time: 9 * time.Second}, 1000*time.Hour, 1000) {
		t.Errorf("below the caps the main experiment has no run or send-back limit")
	}
	if !r.truncated(4, cost.Cost{Tok: 10}, 0, 0) || !r.truncated(19, cost.Cost{Time: 20 * time.Second}, 0, 0) {
		t.Errorf("reaching either cap truncates")
	}
	if got := r.tokLeft(4, cost.Cost{Tok: 4}); got != 6 {
		t.Errorf("tok left: want 6, got %v", got)
	}
	if got := r.timeLeft(19, cost.Cost{Time: 5 * time.Second}, 0); got != 15*time.Second {
		t.Errorf("time left: want 15s, got %v", got)
	}
}

func TestLimits_shouldTruncateATrialWhoseWorkDirectoryPassedItsQuota(t *testing.T) {
	// setup: 21 GB in the work directory (plan 3.6: exhaustion by the
	// agent's work is a truncation)
	r := &run{phase: "pilot"}
	r.noteUsage(map[string]any{"work_kb": "21000000", "work_inodes": "1000", "harness_kb": "1", "harness_inodes": "1"})

	// assert
	if !r.truncated(4, cost.Cost{}, time.Hour, 0) {
		t.Errorf("want the trial truncated")
	}
}

func TestLimits_shouldNotTruncateATrialWithinItsQuota(t *testing.T) {
	// setup: a typical work directory (70 MB, 1,300 files)
	r := &run{phase: "pilot"}
	r.noteUsage(map[string]any{"work_kb": "70000", "work_inodes": "1300", "harness_kb": "1", "harness_inodes": "1"})

	// assert
	if r.truncated(4, cost.Cost{}, time.Hour, 0) {
		t.Errorf("want the trial to go on")
	}
}

func TestLimits_shouldTruncateATrialWithTooManyFiles(t *testing.T) {
	// setup
	r := &run{phase: "pilot"}
	r.noteUsage(map[string]any{"work_kb": "70000", "work_inodes": "2000001", "harness_kb": "1", "harness_inodes": "1"})

	// assert
	if !r.truncated(4, cost.Cost{}, time.Hour, 0) {
		t.Errorf("want the trial truncated")
	}
}

func mainRun(t *testing.T, caps string) (*run, error) {
	t.Helper()
	dir := t.TempDir()
	capsFile, token := filepath.Join(dir, "caps.json"), filepath.Join(dir, "token")
	_ = os.WriteFile(capsFile, []byte(caps), 0o644)
	_ = os.WriteFile(token, []byte("x"), 0o644)
	return newRun("T", "a", 1, "main", filepath.Join(dir, "record"), token, ".", capsFile)
}

func TestNewRun_shouldRefuseCapsWithoutAStageOneCap(t *testing.T) {
	// execute: caps.json from before G34 has no Stage1
	_, err := mainRun(t, `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1}`)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestNewRun_shouldRunTheMainExperimentUpToTheCapsLastStage(t *testing.T) {
	// execute: stages cut to 1..30 (plan 3.4, assumption G35)
	r, err := mainRun(t, `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1,"Stage1":{"Tok":1,"Time":1000000000},"LastStage":30}`)

	// assert
	if err != nil || r.lastStage != 30 {
		t.Errorf("want last stage 30, got %+v (%v)", r, err)
	}
}
