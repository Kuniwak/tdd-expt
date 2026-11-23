package backup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGog writes a gog stand-in that logs its arguments, one call per line,
// and answers an upload with a new file ID (or the replaced one).
func fakeGog(t *testing.T) (path, log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(t.TempDir(), "gog.log")
	script := `#!/bin/sh
echo "$*" >> "$FAKE_GOG_LOG"
id=
while [ $# -gt 0 ]; do [ "$1" = --replace ] && id=$2; shift; done
if [ -z "$id" ]; then n=$(wc -l < "$FAKE_GOG_LOG" | tr -d ' '); id="FILE$n"; fi
printf 'id\t%s\nname\tx\n' "$id"
`
	if err := os.WriteFile(filepath.Join(bin, "gog"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin + ":" + os.Getenv("PATH"), log
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runBackup runs scripts/backup-runs.sh and returns the gog calls it made.
func runBackup(t *testing.T, runs, state, path, log string) []string {
	t.Helper()
	_ = os.WriteFile(log, nil, 0o644)
	cmd := exec.Command("bash", "../scripts/backup-runs.sh", runs, "FOLDER", state)
	cmd.Env = append(os.Environ(), "PATH="+path, "FAKE_GOG_LOG="+log, "BACKUP_TMP="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("backup-runs.sh: %v\n%s", err, out)
	}
	b, _ := os.ReadFile(log)
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func fixture(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	write(t, filepath.Join(runs, "calibration", "pair201", "a.txt"), "a")
	write(t, filepath.Join(runs, "shakedown", "batch1", "b.txt"), "b")
	write(t, filepath.Join(runs, "shakedown", "batch2", "c.txt"), "c")
	write(t, filepath.Join(runs, "faults-5.txt"), "f")
	return runs
}

func TestBackupRuns_shouldUploadOneArchivePerUnitOnTheFirstRun(t *testing.T) {
	// setup: whole directories are units, except that each child of
	// shakedown is one, and loose files at the top form one unit.
	runs := fixture(t)
	path, log := fakeGog(t)
	state := filepath.Join(t.TempDir(), "state.tsv")

	// exercise
	calls := runBackup(t, runs, state, path, log)

	// verify
	want := []string{"calibration.tar.zst", "shakedown__batch1.tar.zst", "shakedown__batch2.tar.zst", "_top.tar.zst"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %q, want one create per unit %q", calls, want)
	}
	for _, name := range want {
		found := false
		for _, c := range calls {
			if strings.Contains(c, "--name "+name) && strings.Contains(c, "--parent FOLDER") && !strings.Contains(c, "--replace") {
				found = true
			}
		}
		if !found {
			t.Errorf("no create of %s in %q", name, calls)
		}
	}
}

func TestBackupRuns_shouldUploadNothingWhenNothingChanged(t *testing.T) {
	// setup
	runs := fixture(t)
	path, log := fakeGog(t)
	state := filepath.Join(t.TempDir(), "state.tsv")
	runBackup(t, runs, state, path, log)

	// exercise
	calls := runBackup(t, runs, state, path, log)

	// verify
	if len(calls) != 0 {
		t.Errorf("calls = %q, want none", calls)
	}
}

func TestBackupRuns_shouldReplaceOnlyTheChangedUnitAndCreateANewOne(t *testing.T) {
	// setup
	runs := fixture(t)
	path, log := fakeGog(t)
	state := filepath.Join(t.TempDir(), "state.tsv")
	first := runBackup(t, runs, state, path, log)
	write(t, filepath.Join(runs, "shakedown", "batch2", "c.txt"), "changed")
	write(t, filepath.Join(runs, "shakedown", "batch3", "d.txt"), "d")

	// exercise
	calls := runBackup(t, runs, state, path, log)

	// verify: batch2 is replaced in place under the ID its creation got, and
	// batch3 is created.
	var batch2ID string
	for i, c := range first {
		if strings.Contains(c, "shakedown__batch2") {
			batch2ID = "FILE" + string(rune('1'+i))
		}
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %q, want a replace and a create", calls)
	}
	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "--replace "+batch2ID) {
		t.Errorf("calls = %q, want --replace %s for batch2", calls, batch2ID)
	}
	if !strings.Contains(joined, "--name shakedown__batch3.tar.zst") {
		t.Errorf("calls = %q, want a create of batch3", calls)
	}
}

func TestBackupRuns_shouldPutTheUnitsFilesInItsArchive(t *testing.T) {
	// setup: keep the archives to read them back.
	runs := fixture(t)
	path, log := fakeGog(t)
	keep := t.TempDir()
	cmd := exec.Command("bash", "../scripts/backup-runs.sh", runs, "FOLDER", filepath.Join(t.TempDir(), "s.tsv"))
	cmd.Env = append(os.Environ(), "PATH="+path, "FAKE_GOG_LOG="+log, "BACKUP_TMP="+keep, "BACKUP_KEEP=1")

	// exercise
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// verify
	out, err := exec.Command("sh", "-c", "zstd -dc "+filepath.Join(keep, "shakedown__batch1.tar.zst")+" | tar -tf -").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "shakedown/batch1/b.txt") {
		t.Errorf("archive lists %q, want shakedown/batch1/b.txt", out)
	}
}
