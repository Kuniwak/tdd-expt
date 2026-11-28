package main

import (
	"math"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/testability"
)

func TestSummarize_shouldTakeTheMedianShareOfTheBodyPerTest(t *testing.T) {
	// setup: three tests of a body of 10 branches and 20 statements
	tests := []testability.TestCoverage{
		{Name: "a", BranchesCovered: 1, BranchesTotal: 10, StatementsCovered: 2, StatementsTotal: 20},
		{Name: "b", BranchesCovered: 5, BranchesTotal: 10, StatementsCovered: 4, StatementsTotal: 20},
		{Name: "c", BranchesCovered: 3, BranchesTotal: 10, StatementsCovered: 10, StatementsTotal: 20},
	}

	// execute
	s := summarize(tests)

	// assert
	if s.Tests != 3 || s.BranchShareMedian == nil || s.StatementShareMedian == nil ||
		math.Abs(*s.BranchShareMedian-0.3) > 1e-12 || math.Abs(*s.StatementShareMedian-0.2) > 1e-12 {
		t.Errorf("want 3 tests, medians 0.3 and 0.2, got %+v", s)
	}
}

func TestSummarize_shouldLeaveTheMediansMissingWithoutTests(t *testing.T) {
	// execute
	s := summarize(nil)

	// assert: the medians are null in the rows
	if s.Tests != 0 || s.BranchShareMedian != nil || s.StatementShareMedian != nil {
		t.Errorf("want no tests and no median, got %+v", s)
	}
}
