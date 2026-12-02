package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadableRequiresMatchingLocalMetadata(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "sessions")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	// Match the canonical home used by the audit, including on macOS.
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	write := func(dir, name, data string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	valid := `{"type":"session_meta","payload":{"id":"root"}}`
	outside := write(home, "outside.jsonl", valid)
	alias := filepath.Join(root, "alias.jsonl")
	if err := os.Symlink(outside, alias); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	nestedRollout := write(nested, "rollout.jsonl", valid)
	nestedAlias := filepath.Join(root, "nested-alias")
	if err := os.Symlink(nested, nestedAlias); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		path string
		want bool
	}{
		{"valid prefix with corrupt tail", write(root, "valid.jsonl", valid+"\ncorrupt\n"), true},
		{"nested rollout", nestedRollout, true},
		{"nested local alias", filepath.Join(nestedAlias, "rollout.jsonl"), true},
		{"mismatch", write(root, "mismatch.jsonl", strings.Replace(valid, "root", "child", 1)), false},
		{"oversized", write(root, "large.jsonl", strings.Repeat(" ", 1<<20)+valid), false},
		{"directory", root, false},
		{"missing", filepath.Join(root, "missing.jsonl"), false},
		{"symlink outside sessions", alias, false},
		{"symlink outside sessions with trailing separator", alias + string(filepath.Separator), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Readable(home, Thread{ID: "root", Path: tc.path}); got != tc.want {
				t.Errorf("Readable = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHistoryRootDefaultsToCanonicalUserDirectory(t *testing.T) {
	home := t.TempDir()
	expected, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	if root, err := HistoryRoot(); err != nil || root != filepath.Join(expected, ".codex") {
		t.Fatalf("HistoryRoot = %q, %v", root, err)
	}
	t.Setenv("HOME", "")
	if _, err := HistoryRoot(); err == nil {
		t.Fatal("accepted an unavailable user home")
	}
}

func TestUnreadableRolloutLocations(t *testing.T) {
	home := fixtureHome(t)
	for _, path := range []string{
		"sessions/relative.jsonl",
		filepath.Join(home, "sessions", "missing.jsonl"),
		filepath.Join(home, "sessions"),
	} {
		if Readable(home, Thread{ID: "root", Path: path}) {
			t.Errorf("accepted unreadable location %q", path)
		}
	}
	empty := fixtureThread(t, home, "root", "", "")
	if Readable(home, empty) {
		t.Fatal("accepted an empty rollout")
	}
}
