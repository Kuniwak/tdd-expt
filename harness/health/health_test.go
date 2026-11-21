package health_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/health"
)

func TestCheck_shouldFailAnEmptyRecord(t *testing.T) {
	// execute
	got := health.Check(t.TempDir())

	// assert
	if len(got) == 0 {
		t.Error("want failed checks, got none")
	}
}
