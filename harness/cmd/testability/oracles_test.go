package main

import (
	"errors"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

func TestWithOracles_shouldGiveEachRecordFreshOraclesAndCloseThem(t *testing.T) {
	// setup: an oracle that broke while one record was measured must not
	// fail the next record (DR-126)
	starts, closes := 0, 0
	start := func() (oracle.Asks, func() error, error) {
		starts++
		var asks oracle.Asks
		n := starts
		asks[0] = func(string) (bool, error) { return n == 2, nil }
		return asks, func() error { closes++; return nil }, nil
	}
	var answers []bool

	// execute: two records, each asking the first oracle
	for range 2 {
		err := withOracles(start, func(asks oracle.Asks) error {
			ok, err := asks[0]("x")
			answers = append(answers, ok)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// assert: the second record asked servers of its own
	if starts != 2 || closes != 2 || len(answers) != 2 || answers[0] || !answers[1] {
		t.Errorf("want two starts and closes, the second record's own answer; got %d, %d, %v", starts, closes, answers)
	}
}

func TestWithOracles_shouldFailARecordWhoseOraclesDoNotStart(t *testing.T) {
	// setup
	broken := errors.New("no node")
	measured := false

	// execute
	err := withOracles(func() (oracle.Asks, func() error, error) { return oracle.Asks{}, nil, broken },
		func(oracle.Asks) error { measured = true; return nil })

	// assert
	if !errors.Is(err, broken) || measured {
		t.Errorf("want the start's error and no measurement, got %v, measured %v", err, measured)
	}
}
