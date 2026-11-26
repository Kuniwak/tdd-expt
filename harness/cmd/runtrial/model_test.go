package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/env"
)

// modelRun is a pilot run of the subject model m ("" for the default).
func modelRun(t *testing.T, m string) (*run, error) {
	t.Helper()
	dir := t.TempDir()
	token := filepath.Join(dir, "token")
	_ = os.WriteFile(token, []byte("x"), 0o644)
	return newRun(options{group: "T", typ: "a", pair: 1, phase: "pilot", record: filepath.Join(dir, "record"), tokenFile: token, harness: ".", model: m})
}

func TestNewRun_shouldRunTheSubjectModelAtItsPrices(t *testing.T) {
	// execute
	r, err := modelRun(t, "claude-sonnet-5-5")

	// assert: the model is the agent's and its subagents' (G48), and the
	// record names it for the tools after the trial
	if err != nil {
		t.Fatal(err)
	}
	if r.model != "claude-sonnet-5-5" || r.pricing.Prices != cost.Sonnet55 {
		t.Errorf("want Sonnet 5.5 at its prices, got %q at %+v", r.model, r.pricing)
	}
	if !slices.Contains(r.execArgs(&env.Trial{Agent: "a"}), "CLAUDE_CODE_SUBAGENT_MODEL=claude-sonnet-5-5") {
		t.Errorf("want the subagents on Sonnet 5.5, got %v", r.execArgs(&env.Trial{Agent: "a"}))
	}
	if got, err := cost.RecordModel(r.record); err != nil || got != "claude-sonnet-5-5" {
		t.Errorf("want the record to name Sonnet 5.5, got %q (%v)", got, err)
	}
}

func TestNewRun_shouldRunOpusWithoutAModel(t *testing.T) {
	// execute
	r, err := modelRun(t, "")

	// assert: the main experiment's model and baseline
	if err != nil {
		t.Fatal(err)
	}
	if r.model != "claude-opus-5-5" || r.pricing.Prices != cost.Opus55 || r.baseline() != filepath.Join(r.harness, "env", "probe-baseline-T.json") {
		t.Errorf("want Opus 5.5 with the group's baseline, got %q at %+v, %s", r.model, r.pricing, r.baseline())
	}
}

func TestNewRun_shouldRefuseAModelWithoutAPriceTable(t *testing.T) {
	// execute
	_, err := modelRun(t, "claude-fable-5-2")

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestBaseline_shouldBeTheModelsOwnForAnotherModel(t *testing.T) {
	// setup
	r, err := modelRun(t, "claude-haiku-5-5")
	if err != nil {
		t.Fatal(err)
	}

	// execute, assert: the probe of another model differs in its model
	if want := filepath.Join(r.harness, "env", "probe-baseline-T-claude-haiku-5-5.json"); r.baseline() != want {
		t.Errorf("want %s, got %s", want, r.baseline())
	}
}

func TestRecordModel_shouldBeOpusForARecordWithoutAModel(t *testing.T) {
	// execute: a record of the main experiment
	got, err := cost.RecordModel(t.TempDir())

	// assert
	if err != nil || got != "claude-opus-5-5" {
		t.Errorf("want Opus 5.5, got %q (%v)", got, err)
	}
}
