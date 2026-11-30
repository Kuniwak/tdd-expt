package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScheme_shouldReadTheSchemeBlindWrote(t *testing.T) {
	dir := t.TempDir()
	// the build scheme was withdrawn (DR-108): no default without scheme.txt
	if sc, err := scheme(dir); err == nil {
		t.Errorf("want an error without scheme.txt, got %q", sc.Name)
	}
	if err := os.WriteFile(filepath.Join(dir, "scheme.txt"), []byte("overfit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if sc, err := scheme(dir); err != nil || sc.Name != "overfit" {
		t.Errorf("want overfit, got %q, %v", sc.Name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scheme.txt"), []byte("lalr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := scheme(dir); err == nil {
		t.Error("want an error for an unknown scheme")
	}
}

func TestBlindScheme_shouldRequireTheScheme(t *testing.T) {
	// the build scheme was withdrawn (DR-108), so blind has no default
	if _, err := blindScheme(""); err == nil {
		t.Error("want an error without -scheme")
	}
	if sc, err := blindScheme("overfit"); err != nil || sc.Name != "overfit" {
		t.Errorf("want overfit, got %q, %v", sc.Name, err)
	}
	if sc, err := blindScheme("testform"); err != nil || sc.Name != "testform" {
		t.Errorf("want testform, got %q, %v", sc.Name, err)
	}
}

func TestCoderArgs_shouldReadThePromptFromAFileInTheContainer(t *testing.T) {
	// execute
	args := coderArgs("agent-1")

	// assert: claude reads the prompt file on standard input inside the
	// container (G160), so no stdin has to arrive through docker exec in
	// time; the flags the session appends follow as "$@"
	i := slices.Index(args, "agent-1")
	if i < 0 || len(args) < i+4 || args[i+1] != "sh" || args[i+2] != "-c" ||
		!strings.Contains(args[i+3], `exec claude "$@" < `+promptPath) {
		t.Fatalf("want sh -c running claude on %s, got %q", promptPath, args)
	}
	rest := args[i+4:]
	if len(rest) < 2 || rest[0] != "sh" || rest[1] != "--strict-mcp-config" {
		t.Errorf("want $0 and then claude's flags, got %q", rest)
	}
}
