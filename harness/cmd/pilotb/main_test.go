package main

import (
	"strings"
	"testing"
)

func TestDecisionText_shouldKeepTheSubjectWhenNoDifferenceIsSeen(t *testing.T) {
	// setup: DR-115 (decision 3): with no difference, the subject stays and
	// the pilot a goes on; nothing is left for the owner to choose.

	// exercise
	got := decisionText(false)

	// verify
	for _, banned := range []string{"repetitions", "stronger subject", "owner decides"} {
		if strings.Contains(got, banned) {
			t.Errorf("decisionText(false) = %q, must not offer %q", got, banned)
		}
	}
	if !strings.Contains(got, "pilot a") || !strings.Contains(got, "limitation") {
		t.Errorf("decisionText(false) = %q, want it to go on to pilot a and report a limitation", got)
	}
}

func TestDecisionText_shouldGoOnToPilotAWhenTheStylesDiffer(t *testing.T) {
	// exercise
	got := decisionText(true)

	// verify
	if !strings.Contains(got, "go on to pilot a") {
		t.Errorf("decisionText(true) = %q", got)
	}
}
