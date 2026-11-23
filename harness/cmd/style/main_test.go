package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScheme_shouldReadTheSchemeBlindWrote(t *testing.T) {
	dir := t.TempDir()
	if sc, err := scheme(dir); err != nil || sc.Name != "build" {
		t.Errorf("want build without scheme.txt, got %q, %v", sc.Name, err)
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
