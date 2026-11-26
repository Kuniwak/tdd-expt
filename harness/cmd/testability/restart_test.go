package main

import (
	"errors"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

func TestRestarting_shouldAskFreshOraclesAfterOneFailed(t *testing.T) {
	// setup: a client of an oracle that failed stays broken, so a
	// measurement that leaves out the failed input (DR-128) must ask the
	// next one of fresh servers
	starts, closes := 0, 0
	start := func() (oracle.Asks, func() error, error) {
		starts++
		var asks oracle.Asks
		broken := false
		for d := range asks {
			asks[d] = func(in string) (bool, error) {
				if broken || in == "bad" {
					broken = true
					return false, errors.New("broken")
				}
				return true, nil
			}
		}
		return asks, func() error { closes++; return nil }, nil
	}
	r, err := newRestarting(start)
	if err != nil {
		t.Fatal(err)
	}
	asks := r.Asks()

	// execute
	_, errBad := asks[0]("bad")
	ok, errNext := asks[0]("good")

	// assert
	if errBad == nil || errNext != nil || !ok || starts != 2 || closes != 1 {
		t.Errorf("want the failure, then an answer of fresh servers; got %v, %v %v, %d starts, %d closes", errBad, ok, errNext, starts, closes)
	}
}

func TestFiles_shouldKeepTheSensitivityAnalysisApartFromThePrimaryRows(t *testing.T) {
	// execute
	primary, sensitivity := tool{}, tool{precondition: true}

	// assert: the primary rows and errors stay as they are (DR-128)
	if primary.rowsName() != "testability.jsonl" || primary.errorName() != errorFile {
		t.Errorf("want the primary files, got %s, %s", primary.rowsName(), primary.errorName())
	}
	if sensitivity.rowsName() != "testability-precondition.jsonl" || sensitivity.errorName() != "testability-precondition-error.txt" {
		t.Errorf("want the sensitivity analysis's files, got %s, %s", sensitivity.rowsName(), sensitivity.errorName())
	}
}
