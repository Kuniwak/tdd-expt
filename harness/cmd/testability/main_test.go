package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: a record without its files; the error must not show the
	// record's path, whose last element is the group (blinding, G42;
	// independent audit).
	rec := filepath.Join(t.TempDir(), "pair3", "attempt1", "T")

	// execute: the record's error cannot be kept either, as the record's
	// directory does not exist
	err := once(rec, func(rec string) error { return tool{}.record(rec, nil) })

	// assert
	if err == nil || strings.Contains(err.Error(), "/T") || !strings.Contains(err.Error(), "pair 3 attempt1") {
		t.Errorf("want an error naming pair 3 attempt1 only, got %v", err)
	}
}
