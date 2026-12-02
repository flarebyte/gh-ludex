package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackedSizeCountsCurrentRegularFiles(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	write := func(name string, size int) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	verify := func(want int64) {
		t.Helper()
		got := TrackedSize(context.Background(), dir)
		if got == nil || *got != want {
			t.Fatalf("tracked size = %v, want %d", got, want)
		}
	}
	verify(0)
	odd := "two files\tand\n€"
	write("one", 20)
	write(odd, 200)
	write("deleted", 99)
	write("parent/ignored", 10)
	if err := os.Symlink("one", filepath.Join(dir, "symlink")); err != nil {
		t.Fatal(err)
	}
	git("add", "one", odd, "deleted", "parent/ignored", "symlink")
	git("update-index", "--add", "--cacheinfo", "160000,0123456789012345678901234567890123456789,submodule")
	write("one", 100)
	write("untracked", 100)
	if err := os.Remove(filepath.Join(dir, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "parent"), filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("moved", filepath.Join(dir, "parent")); err != nil {
		t.Fatal(err)
	}
	verify(300)
}
