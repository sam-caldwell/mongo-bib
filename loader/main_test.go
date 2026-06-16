package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsGitURL(t *testing.T) {
	for _, s := range []string{
		"https://github.com/x/y",
		"http://example.com/r",
		"git@github.com:x/y.git",
		"/some/path/r.git",
	} {
		if !isGitURL(s) {
			t.Errorf("isGitURL(%q)=false, want true", s)
		}
	}
	for _, s := range []string{"/tmp/local", "./rel/path", "biblegacy"} {
		if isGitURL(s) {
			t.Errorf("isGitURL(%q)=true, want false", s)
		}
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv("LOADER_TEST_KEY", "set")
	if envOr("LOADER_TEST_KEY", "def") != "set" {
		t.Error("should use env value")
	}
	if envOr("LOADER_TEST_UNSET_KEY", "def") != "def" {
		t.Error("should use default")
	}
}

func TestResolveSourceLocalDir(t *testing.T) {
	dir := t.TempDir()
	got, cleanup, err := resolveSource(dir)
	if err != nil {
		t.Fatalf("resolveSource(dir): %v", err)
	}
	defer cleanup()
	if got != dir {
		t.Errorf("got %q want %q", got, dir)
	}
}

func TestResolveSourceMissingPath(t *testing.T) {
	if _, _, err := resolveSource(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestResolveSourceFileNotDir(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.bib")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resolveSource(f); err == nil {
		t.Fatal("expected error when source is a file, not a directory")
	}
}
