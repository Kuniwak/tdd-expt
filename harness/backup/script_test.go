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

// runBackupOutput runs scripts/backup-runs.sh, keeping the archives in keep,
// and returns its combined output and error.
func runBackupOutput(t *testing.T, runs, state, path, log, keep string) (string, error) {
	t.Helper()
	_ = os.WriteFile(log, nil, 0o644)
	cmd := exec.Command("bash", "../scripts/backup-runs.sh", runs, "FOLDER", state)
	cmd.Env = append(os.Environ(), "PATH="+path, "FAKE_GOG_LOG="+log, "BACKUP_TMP="+keep, "BACKUP_KEEP=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// listArchive returns the paths in a kept archive.
func listArchive(t *testing.T, archive string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", "zstd -dc "+archive+" | tar -tf -").Output()
	if err != nil {
		t.Fatalf("list %s: %v", archive, err)
	}
	return string(out)
}

// unreadable makes a file and a directory that no one can read below dir, as
// a stand-in for the files a running trial removes under the backup, and
// restores them at the end of the test so that the temp dir can be removed.
func unreadable(t *testing.T, dir string) {
	t.Helper()
	f := filepath.Join(dir, "SECRETFILE")
	d := filepath.Join(dir, "SECRETDIR")
	write(t, f, "x")
	write(t, filepath.Join(d, "inner"), "y")
	for _, p := range []string{f, d} {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_ = os.Chmod(f, 0o644)
		_ = os.Chmod(d, 0o755)
	})
}

func runningFixture(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	// pairs.sh: pair 1 accepted, pair 2 redone and running its attempt 2,
	// pair 3 running its attempt 1, pair 4 missing.
	pilot := filepath.Join(runs, "pilot")
	write(t, filepath.Join(pilot, "done.txt"), "1 a attempt1\n")
	write(t, filepath.Join(pilot, "missing.txt"), "4 b\n")
	write(t, filepath.Join(pilot, "pair1", "attempt1", "rec", "a.txt"), "a")
	write(t, filepath.Join(pilot, "pair2", "attempt1", "rec", "b.txt"), "b")
	write(t, filepath.Join(pilot, "pair2", "attempt2", "rec", "c.txt"), "c")
	unreadable(t, filepath.Join(pilot, "pair2", "attempt2", "rec"))
	write(t, filepath.Join(pilot, "pair3", "attempt1", "rec", "d.txt"), "d")
	unreadable(t, filepath.Join(pilot, "pair3", "attempt1", "rec"))
	write(t, filepath.Join(pilot, "pair4", "attempt4", "rec", "e.txt"), "e")
	// pilot-b.sh: rep 1 X accepted, rep 1 R running.
	pb := filepath.Join(runs, "pilot-b")
	write(t, filepath.Join(pb, "done.txt"), "1 X attempt1\n")
	write(t, filepath.Join(pb, "missing.txt"), "")
	write(t, filepath.Join(pb, "rep1", "X", "attempt1", "f.txt"), "f")
	write(t, filepath.Join(pb, "rep1", "R", "attempt1", "g.txt"), "g")
	unreadable(t, filepath.Join(pb, "rep1", "R", "attempt1"))
	// measure42.sh: S1 accepted, S2 running.
	m := filepath.Join(runs, "measure42")
	write(t, filepath.Join(m, "done.txt"), "S1 attempt1\n")
	write(t, filepath.Join(m, "missing.txt"), "")
	write(t, filepath.Join(m, "S1", "attempt1", "h.txt"), "h")
	write(t, filepath.Join(m, "S2", "attempt1", "i.txt"), "i")
	unreadable(t, filepath.Join(m, "S2", "attempt1"))
	return runs
}

func TestBackupRuns_shouldSkipTheAttemptsOfTrialsStillRunningWithoutShowingTheirPaths(t *testing.T) {
	// setup
	runs := runningFixture(t)
	path, log := fakeGog(t)
	keep := t.TempDir()

	// exercise
	out, err := runBackupOutput(t, runs, filepath.Join(t.TempDir(), "s.tsv"), path, log, keep)

	// verify: the backup goes to its end, shows no path below a unit, and
	// leaves out the running attempts but keeps the finished ones.
	if err != nil {
		t.Fatalf("backup-runs.sh: %v\n%s", err, out)
	}
	for _, s := range []string{"SECRET", "pair2/", "pair3/", "rep1/R", "S2/", "/rec"} {
		if strings.Contains(out, s) {
			t.Errorf("output shows %q:\n%s", s, out)
		}
	}
	if !strings.Contains(out, "backup-runs: 0 error line(s)") {
		t.Errorf("output = %q, want no error lines", out)
	}
	cases := []struct {
		unit, want, notWant string
	}{
		{"pilot__pair1", "pilot/pair1/attempt1/rec/a.txt", ""},
		{"pilot__pair2", "pilot/pair2/attempt1/rec/b.txt", "attempt2"},
		{"pilot__pair4", "pilot/pair4/attempt4/rec/e.txt", ""},
		{"pilot-b__rep1", "pilot-b/rep1/X/attempt1/f.txt", "/R/"},
		{"measure42__S1", "measure42/S1/attempt1/h.txt", ""},
	}
	for _, c := range cases {
		got := listArchive(t, filepath.Join(keep, c.unit+".tar.zst"))
		if !strings.Contains(got, c.want) {
			t.Errorf("%s lists %q, want %s", c.unit, got, c.want)
		}
		if c.notWant != "" && strings.Contains(got, c.notWant) {
			t.Errorf("%s lists %q, want no %s", c.unit, got, c.notWant)
		}
	}
	for _, unit := range []string{"pilot__pair3", "measure42__S2"} {
		if _, err := os.Stat(filepath.Join(keep, unit+".tar.zst")); err == nil {
			t.Errorf("%s was archived, want it skipped while its only attempt runs", unit)
		}
	}
}

func TestBackupRuns_shouldBackUpAnAttemptOnceItsTrialEnds(t *testing.T) {
	// setup
	runs := t.TempDir()
	pilot := filepath.Join(runs, "pilot")
	write(t, filepath.Join(pilot, "done.txt"), "")
	write(t, filepath.Join(pilot, "missing.txt"), "")
	write(t, filepath.Join(pilot, "pair1", "attempt1", "a.txt"), "a")
	path, log := fakeGog(t)
	keep := t.TempDir()
	state := filepath.Join(t.TempDir(), "s.tsv")
	if out, err := runBackupOutput(t, runs, state, path, log, keep); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	write(t, filepath.Join(pilot, "done.txt"), "1 a attempt1\n")

	// exercise
	if out, err := runBackupOutput(t, runs, state, path, log, keep); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// verify
	got := listArchive(t, filepath.Join(keep, "pilot__pair1.tar.zst"))
	if !strings.Contains(got, "pilot/pair1/attempt1/a.txt") {
		t.Errorf("pilot__pair1 lists %q, want the attempt once the pair is done", got)
	}
}

func TestBackupRuns_shouldCountButNotShowTheErrorsOfAFinishedUnitAndGoOn(t *testing.T) {
	// setup: a finished unit holds files tar cannot read.
	runs := fixture(t)
	unreadable(t, filepath.Join(runs, "calibration", "pair201"))
	path, log := fakeGog(t)
	keep := t.TempDir()
	state := filepath.Join(t.TempDir(), "s.tsv")

	// exercise
	out, err := runBackupOutput(t, runs, state, path, log, keep)

	// verify: no path shows, the other units are uploaded, and the count of
	// error lines is printed.
	if err != nil {
		t.Fatalf("backup-runs.sh: %v\n%s", err, out)
	}
	if strings.Contains(out, "SECRET") || strings.Contains(out, "pair201") {
		t.Errorf("output shows a path below a unit:\n%s", out)
	}
	if strings.Contains(out, "backup-runs: 0 error line(s)") || !strings.Contains(out, "error line(s)") {
		t.Errorf("output = %q, want a nonzero count of error lines", out)
	}
	for _, unit := range []string{"shakedown__batch1", "shakedown__batch2", "_top"} {
		if !strings.Contains(out, "uploaded "+unit) {
			t.Errorf("output = %q, want %s uploaded", out, unit)
		}
	}
}

func TestBackupRuns_shouldTryAUnitWithErrorsAgainOnTheNextRun(t *testing.T) {
	// setup
	runs := fixture(t)
	unreadable(t, filepath.Join(runs, "calibration", "pair201"))
	path, log := fakeGog(t)
	keep := t.TempDir()
	state := filepath.Join(t.TempDir(), "s.tsv")
	if out, err := runBackupOutput(t, runs, state, path, log, keep); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// exercise
	out, err := runBackupOutput(t, runs, state, path, log, keep)

	// verify: the unit whose archive may lack files is sent again, in place.
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(log)
	calls := strings.TrimSpace(string(b))
	if strings.Count(calls, "\n") != 0 || !strings.Contains(calls, "--replace") || !strings.Contains(out, "uploaded calibration") {
		t.Errorf("calls = %q, output = %q, want calibration replaced and nothing else", calls, out)
	}
}

func TestBackupRuns_shouldBackUpADoneAttemptOfARunWithoutAMissingFile(t *testing.T) {
	// setup: a run of an earlier pairs.sh that wrote done.txt but no missing.txt
	runs := t.TempDir()
	cal := filepath.Join(runs, "calibration")
	write(t, filepath.Join(cal, "done.txt"), "201 c attempt1\n")
	write(t, filepath.Join(cal, "pair201", "attempt1", "a.txt"), "a")
	path, log := fakeGog(t)
	keep := t.TempDir()
	state := filepath.Join(t.TempDir(), "s.tsv")

	// exercise
	out, err := runBackupOutput(t, runs, state, path, log, keep)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// verify
	got := listArchive(t, filepath.Join(keep, "calibration.tar.zst"))
	if !strings.Contains(got, "calibration/pair201/attempt1/a.txt") || !strings.Contains(out, "0 running attempt(s) left out") {
		t.Errorf("calibration lists %q and the run says %q, want the done attempt in and none left out", got, out)
	}
}
