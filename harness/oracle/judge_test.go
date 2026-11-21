package oracle_test

import (
	"errors"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func constant(accepted bool) oracle.Ask {
	return func(string) (bool, error) { return accepted, nil }
}

func TestJudge(t *testing.T) {
	// setup
	asks := oracle.Asks{
		stage.JSDoc:      constant(true),
		stage.Closure:    constant(false),
		stage.JSDuck:     constant(true),
		stage.TypeScript: constant(false),
	}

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
	asks := oracle.Asks{
		stage.JSDoc:      constant(true),
		stage.Closure:    func(string) (bool, error) { return false, errors.New("down") },
		stage.JSDuck:     constant(true),
		stage.TypeScript: constant(true),
	}

	// execute
	_, err := asks.Judge("x")

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}
