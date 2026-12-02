package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVersionDeadlineWithInheritedStdout(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "codex")
	// A child may keep the pipe open after the version process exits.
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nsleep 1 &\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Version(ctx, binary); err == nil {
		t.Fatal("expected a version error")
	}
	if time.Since(start) > 750*time.Millisecond {
		t.Fatal("version probe waited for the inherited pipe")
	}
}
