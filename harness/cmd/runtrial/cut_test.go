package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

const validCaps = `{"Tok":{"Intercept":0},"Time":{"Intercept":0},"Scale":1,"Stage1":{"Tok":1,"Time":1000000000}}`

// planFile writes the plan's file and returns its path.
func planFile(t *testing.T, p stage.Plan) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), stage.PlanFile)
	if err := os.WriteFile(path, p.Format(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// phaseRun returns the options of a trial of the phase.
func phaseRun(t *testing.T, phase, stagePlan string) options {
	t.Helper()
	dir := t.TempDir()
	capsFile, token := filepath.Join(dir, "caps.json"), filepath.Join(dir, "token")
	_ = os.WriteFile(capsFile, []byte(validCaps), 0o644)
	_ = os.WriteFile(token, []byte("x"), 0o644)
	o := options{group: "T", typ: "a", pair: 1001, phase: phase, record: filepath.Join(dir, "record"), tokenFile: token, harness: ".", stagePlan: stagePlan}
	if phase == "main" {
		o.capsFile = capsFile
	}
	return o
}

func TestNewRun_shouldRunThePlanOfTheStagePlanFile(t *testing.T) {
	for _, phase := range []string{"main", "calibration"} {
		for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
			t.Run(phase+"/"+c.String(), func(t *testing.T) {
				// setup
				p := stage.PlanOf(c)
				o := phaseRun(t, phase, planFile(t, p))

				// execute
				r, err := newRun(o)

				// assert
				if err != nil {
					t.Fatal(err)
				}
				if r.plan != p || r.lastStage != p.Last() {
					t.Errorf("want the plan %v up to %d, got %v up to %d", c, p.Last(), r.plan.Cut(), r.lastStage)
				}
				if phase == "main" && r.caps.Plan != p {
					t.Errorf("want the caps of the plan, got %v", r.caps.Plan.Cut())
				}
				got, err := stage.RecordPlan(o.record)
				if err != nil || got != p {
					t.Errorf("want the plan recorded, got %v (%v)", got.Cut(), err)
				}
			})
		}
	}
}

func TestNewRun_shouldRecordTheFullPlanWithoutAStagePlanFile(t *testing.T) {
	// setup
	o := phaseRun(t, "main", "")

	// execute
	r, err := newRun(o)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if r.plan != stage.Full || r.lastStage != stage.Count {
		t.Errorf("want the full plan, got %v up to %d", r.plan.Cut(), r.lastStage)
	}
	b, err := os.ReadFile(filepath.Join(o.record, stage.PlanFile))
	if err != nil || string(b) != string(stage.Full.Format()) {
		t.Errorf("want the full plan recorded, got %q (%v)", b, err)
	}
}

func TestNewRun_shouldRefuseABadStagePlanFile(t *testing.T) {
	// setup
	bad := filepath.Join(t.TempDir(), stage.PlanFile)
	_ = os.WriteFile(bad, []byte("1 2 3"), 0o644)

	for name, path := range map[string]string{"a bad plan": bad, "a missing file": bad + ".absent"} {
		t.Run(name, func(t *testing.T) {
			// execute
			_, err := newRun(phaseRun(t, "main", path))

			// assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestNewRun_shouldRefuseAPilotBStartOutsideThePlan(t *testing.T) {
	// setup: stages 35..36 are cut with TypeScript
	o := pilotB(t, startDir(t))
	o.firstStage, o.lastStage = 35, 36
	o.stagePlan = planFile(t, stage.PlanOf(stage.CutTypeScript))

	// execute
	_, err := newRun(o)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}
