package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/pilotb"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestNewRun_shouldMergePairsOfStagesInThePilotB(t *testing.T) {
	// setup
	o := pilotB(t, startDir(t))
	o.merge = true

	// execute
	r, err := newRun(o)

	// assert
	if err != nil || !r.merge {
		t.Errorf("want a merged trial, got %+v (%v)", r, err)
	}
}

func TestNewRun_shouldRefuseToMergeOutsideThePilotBOrWithoutPairs(t *testing.T) {
	testCases := map[string]func(o *options){
		"pilot":                   func(o *options) { o.phase, o.startDir, o.firstStage, o.lastStage = "pilot", "", 0, 0 },
		"an odd number of stages": func(o *options) { o.lastStage = 19 },
		"pairs not from 11":       func(o *options) { o.firstStage = 12 },
	}
	for name, change := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			o := pilotB(t, startDir(t))
			o.merge = true
			change(&o)

			// execute
			_, err := newRun(o)

			// assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestOpening_shouldSendTheMergedRequestWhenMerging(t *testing.T) {
	// setup
	r := &run{phase: "pilot-b", typ: stage.TypeA, start: &start{dir: "R", first: 11}, merge: true}

	// execute
	k, msg := r.opening()

	// assert
	if k != 11 || msg != pilotb.MergedOpening(stage.TypeA, 11) {
		t.Errorf("got %d %q", k, msg)
	}
}

func TestSeed_shouldRecordThatTheTrialMergesStages(t *testing.T) {
	// setup
	r := &run{record: t.TempDir(), lastStage: 20, start: &start{dir: startDir(t), first: 11}, merge: true}

	// execute
	err := r.seed(func(...string) (string, error) { return "", nil }, func(string, string, string) error { return nil }, "agent")

	// assert
	b, _ := os.ReadFile(filepath.Join(r.record, "start.json"))
	var got struct {
		Merged bool `json:"merged"`
	}
	if err != nil || json.Unmarshal(b, &got) != nil || !got.Merged {
		t.Errorf("want merged in start.json, got %s (%v)", b, err)
	}
}

func TestPairScore_shouldKeepTheCounterexampleOfTheSecondStageOverAPassOfTheFirst(t *testing.T) {
	// setup: the last scoring sent a counterexample at stage 14; the next
	// turn passes stage 13 (the first of the pair 13 and 14)
	ce := protocol.Result{Counterexample: &protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "x"}}
	r := &run{start: &start{first: 11}}
	r.remember(14, ce)
	results := map[int]protocol.Result{13: {}, 14: {}}
	score := r.pairScore(func(k int, _ protocol.Scope, _ int) (protocol.Result, error) {
		r.remember(k, results[k])
		return results[k], nil
	})

	// execute and assert: the pass at 13 leaves the counterexample at 14
	if _, err := score(13, protocol.PerTurn, 0); err != nil || r.prevStage != 14 || r.prev.Counterexample == nil {
		t.Errorf("after 13: %d %+v (%v)", r.prevStage, r.prev, err)
	}
	// a pass at 14 is kept
	if _, err := score(14, protocol.PerTurn, 0); err != nil || r.prevStage != 14 || r.prev.Counterexample != nil {
		t.Errorf("after 14: %d %+v (%v)", r.prevStage, r.prev, err)
	}
	// a counterexample at the first stage of a pair is kept
	results[15] = ce
	if _, err := score(15, protocol.PerTurn, 0); err != nil || r.prevStage != 15 || r.prev.Counterexample == nil {
		t.Errorf("after 15: %d %+v (%v)", r.prevStage, r.prev, err)
	}
}
