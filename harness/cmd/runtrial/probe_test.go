package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckBaseline_shouldNotNameTheGroupsBaselineWhenTheProbeDiffers(t *testing.T) {
	for _, g := range []string{"T", "C"} {
		// setup: the baseline of group g and a probe that differs from it
		// in its files
		base := filepath.Join(t.TempDir(), "env", "probe-baseline-"+g+".json")
		if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(base, []byte(`{"files":["a"],"model":"m"}`), 0o644); err != nil {
			t.Fatal(err)
		}

		// execute
		err := checkBaseline(base, []byte(`{"files":["a","b"],"model":"m"}`))

		// assert: the error, which goes to summary.json and the trial's
		// .out file, names the keys that differ but not the baseline's
		// file, whose name tells the group (blinding, G42)
		if err == nil {
			t.Fatalf("group %s: want an error", g)
		}
		msg := err.Error()
		if strings.Contains(msg, "baseline-") || strings.Contains(msg, base) || strings.Contains(msg, g+".json") {
			t.Errorf("group %s: want no baseline file in %q", g, msg)
		}
		if msg != "probe: differs from the baseline: files" {
			t.Errorf("group %s: want the keys that differ, got %q", g, msg)
		}
	}
}

func TestCheckBaseline_shouldWriteTheBaselineWhenThereIsNone(t *testing.T) {
	// setup
	base := filepath.Join(t.TempDir(), "probe-baseline-C.json")

	// execute
	err := checkBaseline(base, []byte(`{"files":[]}`))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(base); err != nil || string(b) != `{"files":[]}` {
		t.Errorf("want the probe written as the baseline, got %q, %v", b, err)
	}
}

func TestCheckBaseline_shouldAcceptAProbeLikeTheBaseline(t *testing.T) {
	base := filepath.Join(t.TempDir(), "probe-baseline-T.json")
	if err := os.WriteFile(base, []byte(`{"files":["a"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkBaseline(base, []byte(`{"files": ["a"]}`)); err != nil {
		t.Errorf("want no error, got %v", err)
	}
}

func TestCheckBaseline_shouldNotNameTheGroupsBaselineWhenItCannotBeRead(t *testing.T) {
	// setup: a baseline that is a directory, which cannot be read as a file
	base := filepath.Join(t.TempDir(), "probe-baseline-T.json")
	if err := os.Mkdir(base, 0o755); err != nil {
		t.Fatal(err)
	}

	// execute
	err := checkBaseline(base, []byte(`{}`))

	// assert
	if err == nil || strings.Contains(err.Error(), "baseline-") || !strings.HasPrefix(err.Error(), "probe: read the baseline: ") {
		t.Errorf("want an error without the baseline's file, got %v", err)
	}
}

func TestCheckBaseline_shouldNotNameTheGroupsBaselineWhenItCannotBeWritten(t *testing.T) {
	// setup: no baseline, in a directory that does not exist
	base := filepath.Join(t.TempDir(), "missing", "probe-baseline-C.json")

	// execute
	err := checkBaseline(base, []byte(`{}`))

	// assert
	if err == nil || strings.Contains(err.Error(), "baseline-") || !strings.HasPrefix(err.Error(), "probe: write the baseline: open: ") {
		t.Errorf("want an error without the baseline's file, got %v", err)
	}
}
