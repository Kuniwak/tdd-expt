package main

import "testing"

func TestRestoreNote_shouldPoolBothTrialsSortedWithoutDetails(t *testing.T) {
	// setup: T failed at stages 3 and 10, C at 2 and 10; the order in which
	// the trials ran must not show (blinding, G42)
	got := restoreNote("12", "attempt1", []int{3, 10}, []int{2, 10})

	// assert
	want := "pair 12 attempt1: restoring the dependencies failed at 4 stage ends (stages 2 3 10 10; details in stage-end-restore.txt of each record)"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
	if restoreNote("1", "attempt1", nil, nil) != "" {
		t.Error("want no note without failures")
	}
}
