package project

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckoutScope(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "project")
	git := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	git("init", "-q", repo)
	git("-C", repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-qm", "fixture")
	worktree := filepath.Join(tmp, "worktree")
	git("-C", repo, "worktree", "add", "-q", "--detach", worktree)
	child := filepath.Join(repo, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(repo, "nested")
	git("init", "-q", nested)
	alias := filepath.Join(tmp, "alias")
	if err := os.Symlink(child, alias); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_DIR", filepath.Join(nested, ".git"))
	root, match, err := Scope(context.Background(), child)
	if err != nil {
		t.Fatal(err)
	}
	canonicalRepo, err := filepath.EvalSymlinks(repo)
	if err != nil || root != canonicalRepo {
		t.Fatalf("project root = %q, want %q (error %v)", root, canonicalRepo, err)
	}
	for path, want := range map[string]bool{repo: true, child: true, alias: true, nested: false, worktree: false, tmp: false} {
		got, err := match(path)
		if err != nil || got != want {
			t.Errorf("match(%q) = %v, %v; want %v", path, got, err, want)
		}
	}
	if _, err := match(filepath.Join(repo, "deleted")); err == nil {
		t.Error("expected indeterminate scope for deleted path")
	}
}

// Git can exit successfully while a descendant still holds its stdout open.
func TestIdentifyBoundsInheritedOutput(t *testing.T) {
	dir := t.TempDir()
	git := filepath.Join(dir, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\n/bin/sleep 1 &\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, err := identify(context.Background(), dir); !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("identify error = %v, want %v", err, exec.ErrWaitDelay)
	}
}
