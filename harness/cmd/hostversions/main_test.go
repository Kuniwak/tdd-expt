package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	code := run(&out, nil, versions)

	// assert
	if code != 0 || out.String() != hostver.Line(host)+"\n" {
		t.Errorf("want the line, got %d, %q", code, out.String())
	}
}

func TestRun_shouldPassTheCheckWithTheFrozenVersions(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, []string{"-check", writeFreeze(t, host)}, versions)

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
	code := run(&out, []string{"-check", writeFreeze(t, old)}, versions)

	// assert
	if code != 1 || !strings.Contains(out.String(), "differ") || !strings.Contains(out.String(), "node") || strings.Contains(out.String(), "ruby") {
		t.Errorf("want 1 naming node, got %d, %q", code, out.String())
	}
}

func TestRun_shouldTellTheCheckComparedNothingBeforeTheFreeze(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, []string{"-check", filepath.Join(t.TempDir(), "freeze.md")}, versions)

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
	var out bytes.Buffer
	code := run(&out, []string{"-check", path}, versions)

	// assert
	if code != 2 || out.Len() == 0 {
		t.Errorf("want 2 with a message, got %d, %q", code, out.String())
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
	var out bytes.Buffer
	code := run(&out, []string{"-check", path}, versions)

	// assert
	if code != 2 || !strings.Contains(out.String(), "2 lines") {
		t.Errorf("want 2 naming the two lines, got %d, %q", code, out.String())
	}
}

func TestRun_shouldCountTheAcceptedPairsWithAHostChangeFromPairsLog(t *testing.T) {
	// setup: pair 1 accepted after an attempt after which node differed,
	// pair 2 accepted without a change
	runs := t.TempDir()
	log := "2026-12-01T00:00:00Z pair 1 attempt 1: host versions differ after the attempt: node\n" +
		"2026-12-01T00:00:01Z pair 1 attempt 1: faults=[none none ] health=ok\n" +
		"2026-12-01T00:00:02Z pair 2 attempt 1: faults=[none none ] health=ok\n"
	if err := os.WriteFile(filepath.Join(runs, "pairs.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "done.txt"), []byte("1 a attempt1\n2 b attempt1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	var out bytes.Buffer
	code := run(&out, []string{"-count", runs}, versions)

	// assert
	want := "accepted pairs whose host versions differed after their attempt: 1 of 2 (attempts with the difference: 1)\n"
	if code != 0 || out.String() != want {
		t.Errorf("want 0 and %q, got %d, %q", want, code, out.String())
	}
}

func TestRun_shouldFailToCountWithoutPairsLog(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, []string{"-count", t.TempDir()}, versions)

	// assert
	if code != 2 || out.Len() == 0 {
		t.Errorf("want 2 with a message, got %d, %q", code, out.String())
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
	var out bytes.Buffer
	code := run(&out, []string{"-count", runs}, versions)

	// assert
	if code != 2 {
		t.Errorf("want 2, got %d, %q", code, out.String())
	}
}

func TestRun_shouldFailOnUnknownArguments(t *testing.T) {
	for _, args := range [][]string{{"-check"}, {"-count"}, {"-count", "a", "b"}, {"-what", "x"}} {
		// execute
		var out bytes.Buffer
		code := run(&out, args, versions)

		// assert
		if code != 2 {
			t.Errorf("%v: want 2, got %d", args, code)
		}
	}
}
