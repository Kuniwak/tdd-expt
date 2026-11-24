package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/hostver"
)

var host = map[string]string{"java": "openjdk 21", "node": "v22.11.0", "ruby": "ruby 3.3.6"}

func versions() map[string]string { return host }

func writeFreeze(t *testing.T, v map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "freeze.md")
	if err := os.WriteFile(path, []byte("```\n"+hostver.Line(v)+"\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun_shouldPrintTheLineForTheFreezeRecord(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, io.Discard, nil, versions)

	// assert
	if code != 0 || out.String() != hostver.Line(host)+"\n" {
		t.Errorf("want the line, got %d, %q", code, out.String())
	}
}

func TestRun_shouldPassTheCheckWithTheFrozenVersions(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, io.Discard, []string{"-check", writeFreeze(t, host)}, versions)

	// assert
	if code != 0 || out.Len() != 0 {
		t.Errorf("want 0 and nothing printed, got %d, %q", code, out.String())
	}
}

func TestRun_shouldFailTheCheckNamingTheToolsThatDiffer(t *testing.T) {
	// setup
	old := map[string]string{"java": "openjdk 21", "node": "v22.10.0", "ruby": "ruby 3.3.6"}

	// execute
	var out bytes.Buffer
	code := run(&out, io.Discard, []string{"-check", writeFreeze(t, old)}, versions)

	// assert
	if code != 1 || !strings.Contains(out.String(), "differ") || !strings.Contains(out.String(), "node") || strings.Contains(out.String(), "ruby") {
		t.Errorf("want 1 naming node, got %d, %q", code, out.String())
	}
}

func TestRun_shouldTellTheCheckComparedNothingBeforeTheFreeze(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, io.Discard, []string{"-check", filepath.Join(t.TempDir(), "freeze.md")}, versions)

	// assert (G137)
	if code != 0 || !strings.Contains(out.String(), "not compared") {
		t.Errorf("want 0 and not compared, got %d, %q", code, out.String())
	}
}

func TestRun_shouldFailTheCheckOnARecordWithoutTheLine(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), "freeze.md")
	if err := os.WriteFile(path, []byte("# Freeze\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-check", path}, versions)

	// assert
	if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "hostversions: ") {
		t.Errorf("want 2 with the message on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldFailTheCheckOnARecordWithTwoLines(t *testing.T) {
	// setup: the fixing before the pilot b wrote the line; the freeze must
	// not write another (G137)
	path := filepath.Join(t.TempDir(), "freeze.md")
	line := hostver.Line(host)
	if err := os.WriteFile(path, []byte("```\n"+line+"\n```\n```\n"+line+"\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-check", path}, versions)

	// assert
	if code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "2 lines") {
		t.Errorf("want 2 naming the two lines on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

// writeRuns writes pairs.log and done.txt of a runs directory: pair 1
// accepted at 2026-12-01 00:00:01 after an attempt after which node
// differed, pair 2 accepted at 2026-12-02 00:00:00 without a change.
func writeRuns(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	log := "2026-12-01T00:00:00Z pair 1 attempt 1: host versions differ after the attempt: node\n" +
		"2026-12-01T00:00:01Z pair 1 attempt 1: faults=[none none ] health=ok\n" +
		"2026-12-02T00:00:00Z pair 2 attempt 1: faults=[none none ] health=ok\n"
	if err := os.WriteFile(filepath.Join(runs, "pairs.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "done.txt"), []byte("1 a attempt1\n2 b attempt1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestRun_shouldCountTheAcceptedPairsWithAHostChangeAndByVersion(t *testing.T) {
	// setup: versions added on 2026-12-01 at 12:00, between the two pairs
	freeze := writeFreeze(t, host)
	newer := map[string]string{"java": "openjdk 21", "node": "v22.12.0", "ruby": "ruby 3.3.6"}
	f, _ := os.OpenFile(freeze, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(hostver.AddedLine(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), newer) + "\n")
	f.Close()

	// execute
	var out bytes.Buffer
	code := run(&out, io.Discard, []string{"-count", freeze, writeRuns(t)}, versions)

	// assert
	want := "accepted pairs whose host versions differed after their attempt: 1 of 2 (attempts with the difference: 1)\n" +
		"accepted pairs by host versions: frozen 1, added at 2026-12-01T12:00:00Z 1\n"
	if code != 0 || out.String() != want {
		t.Errorf("want 0 and %q, got %d, %q", want, code, out.String())
	}
}

func TestRun_shouldCountWithoutTheFreezeRecordBeforeItExists(t *testing.T) {
	// execute: the shakedown, before the fixing before the pilot b (G137)
	var out bytes.Buffer
	code := run(&out, io.Discard, []string{"-count", filepath.Join(t.TempDir(), "freeze.md"), writeRuns(t)}, versions)

	// assert
	want := "accepted pairs whose host versions differed after their attempt: 1 of 2 (attempts with the difference: 1)\n" +
		"accepted pairs by host versions: no freeze record\n"
	if code != 0 || out.String() != want {
		t.Errorf("want 0 and %q, got %d, %q", want, code, out.String())
	}
}

func TestRun_shouldFailToCountWithAMalformedFreezeRecord(t *testing.T) {
	// setup
	freeze := filepath.Join(t.TempDir(), "freeze.md")
	if err := os.WriteFile(freeze, []byte("# Freeze\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-count", freeze, writeRuns(t)}, versions)

	// assert
	if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "hostversions: ") {
		t.Errorf("want 2 with the message on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldFailToCountWithoutPairsLog(t *testing.T) {
	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-count", writeFreeze(t, host), t.TempDir()}, versions)

	// assert
	if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "hostversions: ") {
		t.Errorf("want 2 with the message on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldFailToCountWithAMalformedDoneTxt(t *testing.T) {
	// setup
	runs := t.TempDir()
	for name, body := range map[string]string{"pairs.log": "", "done.txt": "1 a\n"} {
		if err := os.WriteFile(filepath.Join(runs, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-count", writeFreeze(t, host), runs}, versions)

	// assert
	if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "hostversions: ") {
		t.Errorf("want 2 with the message on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldPrintTheLineOfAddedVersionsAndTheReasonOnTheNextLine(t *testing.T) {
	// setup
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	now = func() time.Time { return at }
	defer func() { now = time.Now }()

	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-add", "Ruby could not be restored"}, versions)

	// assert (DR-121, G144): only the two lines go to the standard output,
	// which is appended to freeze.md
	if code != 0 || out.String() != hostver.AddedLine(at, host)+"\nRuby could not be restored\n" || errOut.Len() != 0 {
		t.Errorf("want the added line and the reason only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldPrintNoAddedLineWithABadReason(t *testing.T) {
	// execute
	var out, errOut bytes.Buffer
	code := run(&out, &errOut, []string{"-add", "two\nlines"}, versions)

	// assert: nothing reaches freeze.md when the output is appended to it
	if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "hostversions: ") {
		t.Errorf("want 2 with the message on the standard error only, got %d, %q, %q", code, out.String(), errOut.String())
	}
}

func TestRun_shouldFailOnUnknownArguments(t *testing.T) {
	for _, args := range [][]string{{"-check"}, {"-count"}, {"-count", "a"}, {"-count", "a", "b", "c"}, {"-add"}, {"-add", "a", "b"}, {"-what", "x"}} {
		// execute
		var out, errOut bytes.Buffer
		code := run(&out, &errOut, args, versions)

		// assert: nothing reaches freeze.md when the output is appended to it
		if code != 2 || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "usage: ") {
			t.Errorf("%v: want 2 with the usage on the standard error only, got %d, %q, %q", args, code, out.String(), errOut.String())
		}
	}
}
