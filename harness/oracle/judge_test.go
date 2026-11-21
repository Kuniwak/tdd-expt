package oracle_test

import (
	"errors"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestJudge(t *testing.T) {
	// setup
	asks := oracle.Fixed(requirement.Verdicts{stage.JSDoc: true, stage.JSDuck: true})

	// execute
	got, err := asks.Judge("x")

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if want := (requirement.Verdicts{stage.JSDoc: true, stage.JSDuck: true}); got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestJudge_shouldFailWhenAnOracleFails(t *testing.T) {
	// setup
	asks := oracle.Fixed(requirement.Verdicts{stage.JSDoc: true, stage.JSDuck: true, stage.TypeScript: true})
	asks[stage.Closure] = func(string) (bool, error) { return false, errors.New("down") }

	// execute
	_, err := asks.Judge("x")

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestFixed_shouldAnswerTheGivenVerdicts(t *testing.T) {
	// setup
	want := requirement.Verdicts{stage.Closure: true, stage.TypeScript: true}

	// execute
	got, err := oracle.Fixed(want).Judge("anything")

	// assert
	if err != nil || got != want {
		t.Errorf("want (%v, nil), got (%v, %v)", want, got, err)
	}
}
