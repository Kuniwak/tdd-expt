package blind_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/blind"
)

func TestLabel_shouldNameARecordByPairAndAttemptOnly(t *testing.T) {
	cases := map[string]string{
		"runs/pilot/pair12/attempt2/T":     "pair 12 attempt2",
		"runs/pilot/pair12/attempt2/C/":    "pair 12 attempt2",
		"/abs/pair3/attempt1/C":            "pair 3 attempt1",
		"somewhere/else":                   "a record",
		"runs/pair1/attempt1/X":            "a record",
		"runs/pair4/attempt1/0a1b2c3d4e5f": "pair 4 attempt1",
		"runs/pair4/attempt1/0a1b2c3d4e5":  "a record",
	}
	for rec, want := range cases {
		if got := blind.Label(rec); got != want {
			t.Errorf("Label(%q): want %q, got %q", rec, want, got)
		}
	}
}

func TestScrub_shouldReplaceTheRecordPathInEveryForm(t *testing.T) {
	// setup: a relative record, met as written, cleaned and absolute
	dir := t.TempDir()
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs("runs/pair1/attempt1/T")
	msg := "open runs/pair1/attempt1/T/scoring: no such file; docker -v " + abs + "/scoring/1-1:/s/0; ./runs/pair1/attempt1/T/x"

	// execute
	got := blind.Scrub(msg, "./runs/pair1/attempt1/T/")

	// assert
	if strings.Contains(got, "/T") || strings.Count(got, "<record>") != 3 {
		t.Errorf("want every form of the path replaced, got %q", got)
	}
}

func TestError_shouldLabelAndScrub(t *testing.T) {
	err := blind.Error("runs/pair7/attempt1/C", errors.New("stage 3: read runs/pair7/attempt1/C/turns.jsonl: bad"))
	if got := err.Error(); got != "pair 7 attempt1: stage 3: read <record>/turns.jsonl: bad" {
		t.Errorf("got %q", got)
	}
}
