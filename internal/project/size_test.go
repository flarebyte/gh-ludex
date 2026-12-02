package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestTrackedSizeUnavailableForFailedInventory(t *testing.T) {
	dir := t.TempDir()
	if got := TrackedSize(context.Background(), filepath.Join(dir, "missing")); got != nil {
		t.Fatalf("missing checkout size = %d", *got)
	}
	t.Setenv("PATH", dir)
	if got := TrackedSize(context.Background(), dir); got != nil {
		t.Fatalf("size without Git = %d", *got)
	}
	fakeGit := filepath.Join(dir, "git")
	if err := os.WriteFile(fakeGit, []byte("#!/bin/sh\nprintf 'incomplete record\\000'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := TrackedSize(context.Background(), dir); got != nil {
		t.Fatalf("malformed Git inventory size = %d", *got)
	}
}

func TestTrackedSizeRejectsMalformedAndCancelledRecords(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, tc := range []struct {
		name, inventory, want string
	}{
		{"unexpected mode", "040000 object 0\tpath\x00", "unsupported Git index mode"},
		{"outside checkout", "100644 object 0\t../path\x00", "invalid Git index path"},
		{"unterminated record", "100644 object 0\tpath", "unexpected EOF"},
		{"metadata error", "100644 object 0\t" + strings.Repeat("x", 4096) + "\x00", "could not measure tracked file size"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size, err := trackedSize(context.Background(), root, strings.NewReader(tc.inventory))
			if size != 0 || err == nil || err.Error() != tc.want {
				t.Fatalf("trackedSize = %d, %v, want 0, %s", size, err, tc.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := trackedSize(ctx, root, strings.NewReader("100644 object 0\tpath\x00")); err != context.Canceled {
		t.Fatalf("cancelled inventory returned %v", err)
	}
}

func TestTrackedSizeDeduplicatesIndexStagesAndSkipsBlockedAncestors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "file")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inventory := strings.Join([]string{
		"100644 base 1\tsub/file",
		"100644 ours 2\tsub/file",
		"100644 theirs 3\tsub/file",
		"100644 first 0\tsub/file/behind",
		"100644 second 0\tsub/file/also-behind",
		"",
	}, "\x00")
	got, err := trackedSize(context.Background(), root, strings.NewReader(inventory))
	if err != nil || got != 4 {
		t.Fatalf("trackedSize = %d, %v, want 4 bytes", got, err)
	}
}

func TestTrackedSizeAbandonsInheritedPipeOnCancellation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n/bin/sleep 1 &\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if got := TrackedSize(ctx, dir); got != nil || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("tracked size completed with %v and %v", got, ctx.Err())
	}
}

func TestTrackedFileSizeReportsAncestorLookupErrors(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	longAncestor := strings.Repeat("x", 4096)
	_, err = regularTrackedFileSize(root, filepath.Join(longAncestor, "file"), map[string]bool{".": true})
	if err == nil {
		t.Fatal("expected an error looking up the oversized path component")
	}
}
