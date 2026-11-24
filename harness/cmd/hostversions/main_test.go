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

func TestRun_shouldCountTheRecordsThatDiffer(t *testing.T) {
	// setup
	runs := t.TempDir()
	var dirs []string
	for i, v := range []string{"v22.11.0", "v22.12.0"} {
		d := filepath.Join(runs, "pair1", "attempt1", []string{"a", "b"}[i])
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		b := strings.TrimPrefix(hostver.Line(map[string]string{"java": "openjdk 21", "node": v, "ruby": "ruby 3.3.6"}), "host-versions: ")
		if err := os.WriteFile(filepath.Join(d, "host-versions.json"), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, d)
	}

	// execute
	var out bytes.Buffer
	code := run(&out, append([]string{"-count", writeFreeze(t, host)}, dirs...), versions)

	// assert
	want := "records whose host versions differ from the freeze record: 1 of 2 (unreadable 0), in 1 pairs\n"
	if code != 0 || out.String() != want {
		t.Errorf("want 0 and %q, got %d, %q", want, code, out.String())
	}
}

func TestRun_shouldFailToCountWithoutTheFreezeRecord(t *testing.T) {
	// execute
	var out bytes.Buffer
	code := run(&out, []string{"-count", filepath.Join(t.TempDir(), "freeze.md")}, versions)

	// assert
	if code != 2 {
		t.Errorf("want 2, got %d, %q", code, out.String())
	}
}

func TestRun_shouldFailOnUnknownArguments(t *testing.T) {
	for _, args := range [][]string{{"-check"}, {"-count"}, {"-what", "x"}} {
		// execute
		var out bytes.Buffer
		code := run(&out, args, versions)

		// assert
		if code != 2 {
			t.Errorf("%v: want 2, got %d", args, code)
		}
	}
}
