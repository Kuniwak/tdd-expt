package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun_shouldNameAFailedRecordWithoutItsGroup(t *testing.T) {
	// setup: pair 3 in the layout before DR-109, whose record C has a
	// snapshot repository but no turns.jsonl
	runs := t.TempDir()
	writeFile(t, filepath.Join(runs, "done.txt"), "3 main attempt1\n")
	_ = os.MkdirAll(filepath.Join(runs, "pair3", "attempt1", "C", "harness", "snap.git"), 0o755)
	var log bytes.Buffer

	// execute
	err := run(runs, &log)

	// assert
	if err == nil || strings.Contains(err.Error(), "/C") || strings.Contains(err.Error(), "/T") || !strings.Contains(err.Error(), "pair 3 attempt1") {
		t.Errorf("want an error naming pair 3 attempt1 only, got %v", err)
	}
}

func TestRun_shouldCountTheRecordsWithoutSnapshotsByPair(t *testing.T) {
	// setup: pair 2 in the layout of DR-109, neither record has snapshots
	runs := t.TempDir()
	writeFile(t, filepath.Join(runs, "done.txt"), "2 main attempt1\n")
	writeFile(t, filepath.Join(runs, "pair2", "attempt1", "groups.tsv"), "0123456789ab\tC\nba9876543210\tT\n")
	var log bytes.Buffer

	// execute
	err := run(runs, &log)

	// assert: one line for the pair, without the record names
	if err != nil {
		t.Fatal(err)
	}
	if got := log.String(); got != "pair 2 attempt1: 2 of 2 records have no snapshot repository\npair 2 attempt1 measured\n" {
		t.Errorf("got %q", got)
	}
}

func TestRun_shouldWriteReadingTSVIntoEachRecord(t *testing.T) {
	// setup: pair 1 in the layout before DR-109; both records have an empty
	// snapshot repository and no turns
	runs := t.TempDir()
	writeFile(t, filepath.Join(runs, "done.txt"), "1 main attempt2\n")
	for _, g := range []string{"T", "C"} {
		rec := filepath.Join(runs, "pair1", "attempt2", g)
		if out, err := exec.Command("git", "init", "-q", "--bare", filepath.Join(rec, "harness", "snap.git")).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		writeFile(t, filepath.Join(rec, "turns.jsonl"), "")
		writeFile(t, filepath.Join(rec, "transcript.jsonl"), "")
	}
	var log bytes.Buffer

	// execute
	err := run(runs, &log)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{"T", "C"} {
		b, err := os.ReadFile(filepath.Join(runs, "pair1", "attempt2", g, "reading.tsv"))
		if err != nil || !strings.HasPrefix(string(b), "stage\tbody_lines") {
			t.Errorf("%s: want reading.tsv, got %q, %v", g, b, err)
		}
	}
	if log.String() != "pair 1 attempt2 measured\n" {
		t.Errorf("got %q", log.String())
	}
}

func TestRun_shouldFailWithoutDoneTxt(t *testing.T) {
	// execute
	err := run(t.TempDir(), &bytes.Buffer{})

	// assert
	if err == nil {
		t.Error("want an error")
	}
}
