package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestGroupOf_shouldTakeTheGroupFromTheGroupsFileNotTheCommandLine(t *testing.T) {
	// setup: an attempt directory of pairs.sh (DR-109, decision 2)
	dir := t.TempDir()
	groups := filepath.Join(dir, "groups.tsv")
	if err := os.WriteFile(groups, []byte("0a1b2c3d4e5f\tC\nf0e1d2c3b4a5\tT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testCases := map[string]struct {
		groups, record, phase, want string
		ok                          bool
	}{
		"T from the file":          {groups, filepath.Join(dir, "f0e1d2c3b4a5"), "main", "T", true},
		"C from the file":          {groups, filepath.Join(dir, "0a1b2c3d4e5f"), "pilot", "C", true},
		"a record not in the file": {groups, filepath.Join(dir, "000000000000"), "main", "", false},
		"no file":                  {"", filepath.Join(dir, "f0e1d2c3b4a5"), "main", "", false},
		"the pilot b runs as C":    {"", filepath.Join(dir, "attempt1"), "pilot-b", "C", true},
		"the pilot b with a file":  {groups, filepath.Join(dir, "f0e1d2c3b4a5"), "pilot-b", "T", true},
		"a missing file":           {filepath.Join(dir, "none.tsv"), filepath.Join(dir, "f0e1d2c3b4a5"), "main", "", false},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			got, err := groupOf(tc.groups, tc.record, tc.phase)
			if (err == nil) != tc.ok || got != tc.want {
				t.Errorf("want %q (ok %v), got %q, %v", tc.want, tc.ok, got, err)
			}
		})
	}
}

func TestInstructionFiles_shouldGiveCLAUDEmdToTOnlyAndNothingToC(t *testing.T) {
	// The files go through one docker command for both groups (env.PutFiles),
	// so that only the archive on its standard input differs.
	if got, want := (&run{group: "T"}).instructionFiles(), map[string][]byte{"CLAUDE.md": []byte(stage.Instruction())}; !reflect.DeepEqual(got, want) {
		t.Errorf("T: want %v, got %v", want, got)
	}
	if got := (&run{group: "C"}).instructionFiles(); len(got) != 0 {
		t.Errorf("C: want no files, got %v", got)
	}
}
