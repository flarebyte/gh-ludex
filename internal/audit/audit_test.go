package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRunSeparatesMatchedUnreadableAndUnresolvedSessions(t *testing.T) {
	cwd, home := auditFixture(t)

	for _, tc := range []struct {
		name   string
		page   string
		reason string
		known  bool
	}{
		{"empty", `{"data":[]}`, "no_matching_sessions", true},
		{"matched unreadable", fmt.Sprintf(`{"data":[{"id":"root","cwd":%q,"source":"cli","updatedAt":1}]}`, cwd), "no_readable_sessions", true},
		{"unresolved", fmt.Sprintf(`{"data":[{"id":"root","cwd":%q,"source":"cli","updatedAt":1}]}`, filepath.Join(home, "deleted")), "session_scope_indeterminate", false},
		{"server failure", "null", "history_unavailable", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LUDEX_TEST_LIST", tc.page)
			var output bytes.Buffer
			if status := Run(&output); status != 1 {
				t.Fatalf("exit status = %d", status)
			}
			var got report
			if err := json.Unmarshal(output.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			check := got.ProjectSessions
			if got.Codex.Status != "ready" || check.Reason == nil || *check.Reason != tc.reason ||
				(check.MatchingCount != nil) != tc.known || (check.ReadableCount != nil) != tc.known {
				t.Fatalf("unexpected audit output: %s", output.String())
			}
		})
	}
}

func TestRunWithoutCodexReportsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var output bytes.Buffer
	if status := Run(&output); status != 1 {
		t.Fatalf("exit status = %d", status)
	}
	var got report
	if err := json.Unmarshal(output.Bytes(), &got); err != nil || got.Codex.Reason == nil || *got.Codex.Reason != "codex_not_found" {
		t.Fatalf("unexpected audit output %s: %v", output.String(), err)
	}
}

func TestRunReportsReadyAndPreservesCountsWithoutHistoryHome(t *testing.T) {
	cwd, home := auditFixture(t)
	sessions := filepath.Join(home, "sessions")
	if err := os.Mkdir(sessions, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessions, "root.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"session_meta","payload":{"id":"root"}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LUDEX_TEST_LIST", fmt.Sprintf(`{"data":[{"id":"root","cwd":%q,"path":%q,"source":"cli","updatedAt":2},{"id":"missing","cwd":%q,"source":"cli","updatedAt":1}]}`, cwd, path, cwd))

	var output bytes.Buffer
	if status := Run(&output); status != 0 {
		t.Fatalf("audit returned %d: %s", status, output.String())
	}
	var got report
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	check := got.ProjectSessions
	if check.Status != "ready" || check.Reason != nil ||
		check.MatchingCount == nil || *check.MatchingCount != 2 ||
		check.ReadableCount == nil || *check.ReadableCount != 1 ||
		len(got.Warnings) != 1 || got.Warnings[0].Code != "session_unreadable" {
		t.Fatalf("unexpected partial readiness: %s", output.String())
	}

	t.Setenv("CODEX_HOME", filepath.Join(home, "missing"))
	output.Reset()
	if status := Run(&output); status != 1 {
		t.Fatalf("audit returned %d: %s", status, output.String())
	}
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	check = got.ProjectSessions
	if check.Status != "unknown" || check.MatchingCount == nil || *check.MatchingCount != 2 || check.ReadableCount != nil {
		t.Fatalf("missing home lost indexed count: %s", output.String())
	}
}

func TestRunDistinguishesVersionAndInitializationFailure(t *testing.T) {
	auditFixture(t)
	for _, tc := range []struct {
		name, variable, value, codexStatus, reason string
	}{
		{"version", "LUDEX_TEST_VERSION", "unexpected", "unavailable", "codex_unavailable"},
		{"initialization", "LUDEX_TEST_INIT", "null", "ready", "history_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.variable, tc.value)
			var output bytes.Buffer
			if status := Run(&output); status != 1 {
				t.Fatalf("audit returned %d: %s", status, output.String())
			}
			var got report
			if err := json.Unmarshal(output.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Codex.Status != tc.codexStatus || got.ProjectSessions.Reason == nil || *got.ProjectSessions.Reason != tc.reason {
				t.Fatalf("unexpected audit output: %s", output.String())
			}
		})
	}
}

func auditFixture(t *testing.T) (string, string) {
	t.Helper()
	fixtures, err := filepath.Abs("../session/testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fixtures+string(os.PathListSeparator)+os.Getenv("PATH"))
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	return cwd, home
}
