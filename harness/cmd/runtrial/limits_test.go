package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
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
	return newRun(options{group: "T", typ: "a", pair: 1, phase: "main", record: filepath.Join(dir, "record"), tokenFile: token, harness: ".", capsFile: capsFile})
}

func TestNewRun_shouldRefuseCapsWithoutAStageOneCap(t *testing.T) {
	// execute: caps.json from before G34 has no Stage1
	_, err := mainRun(t, `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1}`)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestLimits_shouldScaleThePilotLimitsOfAPilotBTrial(t *testing.T) {
	// setup: the safety net of the stage-42 measurement, three times the
	// pilot's limits (docs/stage42-measurement-plan.md).
	r := &run{phase: "pilot-b", limitScale: 3}

	// assert
	if r.truncated(42, cost.Cost{}, 23*time.Hour, 299) {
		t.Errorf("a trial with the limits scaled by 3 must go on before 24 hours and 300 send-backs")
	}
	if !r.truncated(42, cost.Cost{}, 24*time.Hour, 0) || !r.truncated(42, cost.Cost{}, time.Hour, 300) {
		t.Errorf("a trial with the limits scaled by 3 stops at 24 hours or 300 send-backs")
	}
	if got := r.timeLeft(42, cost.Cost{}, 20*time.Hour); got != 4*time.Hour {
		t.Errorf("want 4 hours left, got %v", got)
	}
}

func TestNewRun_shouldTakeALimitScaleForAPilotBTrialOnly(t *testing.T) {
	// setup
	o := pilotB(t, startDir(t))
	o.limitScale = 3

	// execute
	r, err := newRun(o)

	// assert
	if err != nil || r.limitScale != 3 {
		t.Fatalf("want a scale of 3, got %v, %v", r, err)
	}
	for name, mod := range map[string]func(*options){
		"below 1":       func(o *options) { o.limitScale = -1 },
		"another phase": func(o *options) { o.phase, o.startDir, o.firstStage, o.lastStage = "pilot", "", 0, 0 },
	} {
		o := pilotB(t, startDir(t))
		o.limitScale = 3
		mod(&o)
		if _, err := newRun(o); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// fakeClock is a clock that waiting moves forward.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time       { return c.t }
func (c *fakeClock) wait(d time.Duration) { c.t = c.t.Add(d) }

func TestSleep_shouldWaitUntilAMinuteAfterTheUsageLimitIsLifted(t *testing.T) {
	// setup
	clock := &fakeClock{t: time.Unix(0, 0)}
	until := clock.t.Add(5 * time.Hour)

	// execute
	(&run{phase: "pilot-b"}).sleep(until, clock.now, clock.wait)

	// assert
	if want := until.Add(time.Minute); !clock.t.Equal(want) {
		t.Errorf("want to wake at %v, got %v", want, clock.t)
	}
}

func TestNewRun_shouldTakeAStopFileForAPilotBTrialOnly(t *testing.T) {
	// setup
	stop := filepath.Join(t.TempDir(), "stop")
	o := pilotB(t, startDir(t))
	o.stopFile = stop

	// execute
	r, err := newRun(o)

	// assert
	if err != nil || r.stopFile != stop {
		t.Fatalf("want the stop file %s, got %v, %v", stop, r, err)
	}
	o = pilotB(t, startDir(t))
	o.phase, o.startDir, o.firstStage, o.lastStage, o.stopFile = "pilot", "", 0, 0, stop
	if _, err := newRun(o); err == nil {
		t.Error("another phase: want an error")
	}
}

func TestLimits_shouldStopAPilotBTrialOnceTheStopFileExists(t *testing.T) {
	// setup: the stop of the stage-42 measurement at the use of the
	// seven-day window (docs/stage42-measurement-plan.md).
	stop := filepath.Join(t.TempDir(), "stop")
	r := &run{phase: "pilot-b", limitScale: 3, stopFile: stop}

	// assert
	if r.truncated(42, cost.Cost{}, time.Hour, 1) {
		t.Errorf("without the stop file the trial goes on")
	}
	if err := os.WriteFile(stop, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !r.truncated(42, cost.Cost{}, time.Hour, 1) {
		t.Errorf("with the stop file the trial stops")
	}
	if (&run{phase: "pilot-b"}).truncated(42, cost.Cost{}, time.Hour, 1) {
		t.Errorf("a trial without a stop file goes on")
	}
}

func TestSleep_shouldWakeEarlyOnceTheStopFileExists(t *testing.T) {
	// setup: the stop file appears 10 minutes into a wait of 5 hours.
	stop := filepath.Join(t.TempDir(), "stop")
	start := time.Unix(0, 0)
	clock := &fakeClock{t: start}
	wait := func(d time.Duration) {
		clock.wait(d)
		if clock.t.Sub(start) >= 10*time.Minute {
			_ = os.WriteFile(stop, nil, 0o644)
		}
	}

	// execute
	(&run{phase: "pilot-b", stopFile: stop}).sleep(start.Add(5*time.Hour), clock.now, wait)

	// assert: it wakes within a minute of the stop file.
	if waited := clock.t.Sub(start); waited < 10*time.Minute || waited > 11*time.Minute {
		t.Errorf("want to wake 10 to 11 minutes in, got %v", waited)
	}
}

func TestPause_shouldWaitForTheGivenDurationBeforeAResend(t *testing.T) {
	// setup
	clock := &fakeClock{t: time.Unix(0, 0)}
	start := clock.t

	// execute
	told := (&run{phase: "pilot"}).pause(4*time.Minute, clock.now, clock.wait)

	// assert: unlike the usage limit, no minute is added (G88)
	if waited := clock.t.Sub(start); waited != 4*time.Minute || told != waited {
		t.Errorf("want to wait and tell 4 minutes, got %v and %v", waited, told)
	}
}

func TestNewRun_shouldWakeTheMainExperimentsUsageLimitWaitsWithTheFileBesideTheCaps(t *testing.T) {
	// execute
	r, err := mainRun(t, `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1,"Stage1":{"Tok":1,"Time":1}}`)

	// assert: the user touches usage-reset beside caps.json after using
	// the reset of the seven-day window (DR-117, decision 1; G124)
	if err != nil || filepath.Base(r.wakeFile) != "usage-reset" || filepath.Dir(r.wakeFile) != filepath.Dir(r.record) {
		t.Errorf("want usage-reset beside caps.json, got %v, %v", r, err)
	}
}

func TestSleep_shouldWakeEarlyOnceTheWakeFileIsTouched(t *testing.T) {
	// setup: the wake file is touched 10 minutes into a wait of 5 days
	wake := filepath.Join(t.TempDir(), "usage-reset")
	start := time.Now()
	clock := &fakeClock{t: start}
	wait := func(d time.Duration) {
		clock.wait(d)
		if clock.t.Sub(start) >= 10*time.Minute {
			_ = os.WriteFile(wake, nil, 0o644)
		}
	}

	// execute
	(&run{phase: "main", wakeFile: wake}).sleep(start.Add(5*24*time.Hour), clock.now, wait)

	// assert: it wakes within a minute of the touch
	if waited := clock.t.Sub(start); waited < 10*time.Minute || waited > 11*time.Minute {
		t.Errorf("want to wake 10 to 11 minutes in, got %v", waited)
	}
}

func TestSleep_shouldNotWakeForAWakeFileTouchedBeforeTheWait(t *testing.T) {
	// setup: the reset was used once, before this wait
	wake := filepath.Join(t.TempDir(), "usage-reset")
	if err := os.WriteFile(wake, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := os.Chtimes(wake, start.Add(-time.Hour), start.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: start}
	until := start.Add(5 * time.Hour)

	// execute
	(&run{phase: "main", wakeFile: wake}).sleep(until, clock.now, clock.wait)

	// assert
	if want := until.Add(time.Minute); !clock.t.Equal(want) {
		t.Errorf("want to wake at %v, got %v", want, clock.t)
	}
}

func TestPause_shouldNotEndAtTheWakeFile(t *testing.T) {
	// setup: the wake file ends only the waits for the usage limit
	wake := filepath.Join(t.TempDir(), "usage-reset")
	if err := os.WriteFile(wake, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Now().Add(-time.Hour)}
	start := clock.t

	// execute
	(&run{phase: "main", wakeFile: wake}).pause(4*time.Minute, clock.now, clock.wait)

	// assert
	if waited := clock.t.Sub(start); waited != 4*time.Minute {
		t.Errorf("want to wait 4 minutes, got %v", waited)
	}
}

func TestLimits_shouldStopAShakedownTrialAtTheGivenRunLimit(t *testing.T) {
	// setup: the accelerated fault injection stops a turn at its time
	// limit (G125)
	r := &run{phase: "shakedown", runLimitOverride: 30 * time.Second}

	// assert
	if r.truncated(1, cost.Cost{}, 29*time.Second, 0) || !r.truncated(1, cost.Cost{}, 30*time.Second, 0) {
		t.Errorf("want the shakedown trial stopped at 30 seconds")
	}
	if got := r.timeLeft(1, cost.Cost{}, 10*time.Second); got != 20*time.Second {
		t.Errorf("time left: want 20s, got %v", got)
	}
}

func TestNewRun_shouldTakeARunLimitInTheShakedownOnly(t *testing.T) {
	cases := map[string]struct {
		phase string
		ok    bool
	}{
		"shakedown": {"shakedown", true},
		"pilot":     {"pilot", false},
		"main":      {"main", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// setup
			o := pilotB(t, "")
			o.firstStage, o.lastStage, o.group, o.phase = 0, 0, "T", tc.phase
			o.capsFile = filepath.Join(t.TempDir(), "caps.json")
			_ = os.WriteFile(o.capsFile, []byte(`{"Stage1":{"Tok":1,"Time":1}}`), 0o644)
			o.runLimit = 30 * time.Second

			// execute
			r, err := newRun(o)

			// assert
			if (err == nil) != tc.ok {
				t.Fatalf("want ok %v, got %v", tc.ok, err)
			}
			if tc.ok && r.runLimit() != 30*time.Second {
				t.Errorf("want a run limit of 30 seconds, got %v", r.runLimit())
			}
		})
	}
}

// waitEnd is the end of the main experiment's waits in the tests below.
var waitEnd = time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)

func TestNewRun_shouldEndTheMainExperimentsWaitsThreeDaysBeforeTheDeadline(t *testing.T) {
	// execute
	r, err := mainRun(t, `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1,"Stage1":{"Tok":1,"Time":1}}`)

	// assert: the day the testability measurement stops (G129)
	if err != nil || !r.waitEnd.Equal(waitEnd) {
		t.Errorf("want the waits to end at %v, got %v, %v", waitEnd, r, err)
	}
	if p := (&run{phase: "pilot"}); !p.waitEnd.IsZero() {
		t.Errorf("want no end of the waits outside the main experiment")
	}
}

func TestSleep_shouldEndAtTheEndOfTheWaitsAndTruncate(t *testing.T) {
	// setup: a wait for the seven-day window that would last 5 days
	clock := &fakeClock{t: waitEnd.Add(-time.Hour)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd}

	// execute
	r.sleep(waitEnd.Add(5*24*time.Hour), clock.now, clock.wait)

	// assert
	if !clock.t.Equal(waitEnd) || !r.truncated(4, cost.Cost{}, 0, 0) {
		t.Errorf("want to wake at %v and truncate, got %v and %v", waitEnd, clock.t, r.truncated(4, cost.Cost{}, 0, 0))
	}
}

func TestSleep_shouldTruncateAWaitBegunAfterTheEndOfTheWaits(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(time.Hour)}
	start := clock.t
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd}

	// execute
	r.sleep(waitEnd.Add(5*time.Hour), clock.now, clock.wait)

	// assert
	if !clock.t.Equal(start) || !r.truncated(4, cost.Cost{}, 0, 0) {
		t.Errorf("want no wait and a truncation, got %v and %v", clock.t.Sub(start), r.truncated(4, cost.Cost{}, 0, 0))
	}
}

func TestSleep_shouldNotTruncateAWaitEndingBeforeTheEndOfTheWaits(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(-5 * time.Hour)}
	until := waitEnd.Add(-2 * time.Hour)
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd}

	// execute
	r.sleep(until, clock.now, clock.wait)

	// assert
	if !clock.t.Equal(until.Add(time.Minute)) || r.truncated(4, cost.Cost{}, 0, 0) {
		t.Errorf("want to wake a minute after the limit without a truncation, got %v and %v", clock.t, r.truncated(4, cost.Cost{}, 0, 0))
	}
}

func TestPause_shouldEndAtTheEndOfTheWaitsAndTruncate(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(-time.Minute)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd}

	// execute
	waited := r.pause(4*time.Minute, clock.now, clock.wait)

	// assert: it tells the minute it waited, not the 4 asked for
	if !clock.t.Equal(waitEnd) || !r.truncated(4, cost.Cost{}, 0, 0) || waited != time.Minute {
		t.Errorf("want to end at %v after a minute and truncate, got %v after %v and %v", waitEnd, clock.t, waited, r.truncated(4, cost.Cost{}, 0, 0))
	}
}

func TestLimits_shouldTruncateAMainTrialAtTheEndOfATurnAfterTheEndOfTheWaits(t *testing.T) {
	// setup: a turn that was not waiting ends after 2026-12-18 0:00, below
	// every cap (DR-120)
	clock := &fakeClock{t: waitEnd.Add(time.Minute)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd, now: clock.now}

	// execute
	got := r.truncated(4, cost.Cost{}, 0, 0)

	// assert
	if !got || !r.deadlineCut {
		t.Errorf("want a truncation by the deadline, got %v, %v", got, r.deadlineCut)
	}
}

func TestLimits_shouldNotTruncateAMainTrialBeforeTheEndOfTheWaits(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(-time.Nanosecond)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd, now: clock.now}

	// execute
	got := r.truncated(4, cost.Cost{}, 0, 0)

	// assert
	if got || r.deadlineCut {
		t.Errorf("want no truncation, got %v, %v", got, r.deadlineCut)
	}
}

func TestLimits_shouldTruncateAMainTrialExactlyAtTheEndOfTheWaits(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd, now: clock.now}

	// assert
	if !r.truncated(4, cost.Cost{}, 0, 0) {
		t.Error("want a truncation at 0:00")
	}
}

func TestLimits_shouldNotTruncateAPilotTrialByTheDeadline(t *testing.T) {
	// setup: the pilot has no end of the waits
	clock := &fakeClock{t: waitEnd.Add(time.Hour)}
	r := &run{phase: "pilot", now: clock.now}

	// assert
	if r.truncated(4, cost.Cost{}, 0, 0) || r.deadlineCut {
		t.Error("want no truncation of the pilot")
	}
}

func TestLimits_shouldNameAWaitEndedByTheDeadlineAsTheDeadline(t *testing.T) {
	// setup: a wait for the usage limit ended at 0:00 (G129)
	clock := &fakeClock{t: waitEnd.Add(-time.Hour)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd, now: clock.now}
	r.sleep(waitEnd.Add(5*time.Hour), clock.now, clock.wait)

	// execute
	got := r.truncated(4, cost.Cost{}, 0, 0)

	// assert
	if !got || !r.deadlineCut {
		t.Errorf("want a truncation by the deadline, got %v, %v", got, r.deadlineCut)
	}
}

func TestLimits_shouldNotNameATruncationAtTheCapsAsTheDeadline(t *testing.T) {
	// setup: the stop file of pilot b, before the deadline
	stop := filepath.Join(t.TempDir(), "stop")
	if err := os.WriteFile(stop, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: waitEnd.Add(time.Hour)}
	r := &run{phase: "pilot-b", stopFile: stop, now: clock.now}

	// assert
	if !r.truncated(4, cost.Cost{}, 0, 0) || r.deadlineCut {
		t.Errorf("want a truncation not by the deadline, got %v", r.deadlineCut)
	}
}

func TestSummary_shouldTellATruncationByTheDeadline(t *testing.T) {
	// setup
	r := &run{deadlineCut: true}

	// execute
	got := r.summary(trial.Summary{Outcome: trial.TruncatedAt}, nil)

	// assert
	if got["deadline"] != true || got["error"] != "" {
		t.Errorf("want deadline true and no error, got %v", got)
	}
}

func TestSummary_shouldNotTellTheDeadlineOtherwise(t *testing.T) {
	// execute
	got := (&run{}).summary(trial.Summary{}, errors.New("broken"))

	// assert
	if got["deadline"] != false || got["error"] != "broken" {
		t.Errorf("want deadline false and the error, got %v", got)
	}
}

func TestEnded_shouldTellTheEndOfTheMainExperimentsTrials(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(-time.Second)}
	r := &run{phase: "main", caps: &cost.Caps{}, waitEnd: waitEnd, now: clock.now}

	// execute
	before := r.ended()
	clock.t = waitEnd
	at := r.ended()

	// assert
	if before || !at || !r.deadlineCut {
		t.Errorf("want false and then true by the deadline, got %v, %v, %v", before, at, r.deadlineCut)
	}
}

func TestEnded_shouldNeverTellItInThePilot(t *testing.T) {
	// setup
	clock := &fakeClock{t: waitEnd.Add(time.Hour)}
	r := &run{phase: "pilot", now: clock.now}

	// assert
	if r.ended() || r.deadlineCut {
		t.Error("want the pilot's trials never ended")
	}
}

func TestConfig_shouldGiveTheTrialTheDeadlineAndTheTruncationOfTheRun(t *testing.T) {
	// setup: a main trial after 2026-12-18 0:00 (DR-120, G139)
	clock := &fakeClock{t: waitEnd.Add(time.Minute)}
	r := &run{phase: "main", typ: stage.TypeA, caps: &cost.Caps{Scale: 2}, waitEnd: waitEnd, now: clock.now}

	// execute
	cfg := r.config(nil, nil, nil, nil, nil)

	// assert: the trial sends no turn, truncates at the end of the turn, and
	// summary.json names the deadline (G140)
	if cfg.Ended == nil || !cfg.Ended() {
		t.Error("want Ended to tell the trial that the trials have ended")
	}
	if cfg.Truncated == nil || !cfg.Truncated(4, cost.Cost{}, 0, 0) {
		t.Error("want Truncated to truncate after the deadline")
	}
	if got := r.summary(trial.Summary{}, nil)["deadline"]; got != true {
		t.Errorf("want deadline true in summary.json, got %v", got)
	}
}

func TestConfig_shouldGiveTheTrialTheCapsBeforeTheDeadline(t *testing.T) {
	// setup: c^_k = 1 dollar at every stage, scale 2: B_4 = 10
	clock := &fakeClock{t: waitEnd.Add(-time.Minute)}
	r := &run{phase: "main", typ: stage.TypeA, caps: &cost.Caps{Scale: 2}, waitEnd: waitEnd, now: clock.now}

	// execute
	cfg := r.config(nil, nil, nil, nil, nil)

	// assert
	if cfg.Ended() {
		t.Error("want the trials not ended before 0:00")
	}
	if cfg.Truncated(4, cost.Cost{Tok: 9.9}, 0, 0) || !cfg.Truncated(4, cost.Cost{Tok: 10}, 0, 0) {
		t.Error("want Truncated to apply the caps at the stage and the cost it is given")
	}
	if got := r.summary(trial.Summary{}, nil)["deadline"]; got != false {
		t.Errorf("want deadline false in summary.json, got %v", got)
	}
}
