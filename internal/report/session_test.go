package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flarebyte/gh-ludex/internal/session"
)

func TestLoadPreservesSelectedMetadataOnDescendantFailure(t *testing.T) {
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
	path := filepath.Join(home, "sessions", "root.jsonl")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"type":"session_meta","payload":{"id":"root","git":{"commit_hash":"fixture-commit"}}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LUDEX_TEST_LIST", fmt.Sprintf(`{"data":[{"id":"root","cwd":%q,"path":%q,"source":"vscode","createdAt":100,"updatedAt":220}]}`, cwd, path))
	t.Setenv("LUDEX_TEST_OTHER_SOURCES", fmt.Sprintf(`{"data":[{"cwd":%q,"source":"exec"},{"cwd":%q,"source":"mcp"},{"cwd":%q,"source":"exec"},{"cwd":%q,"source":{"subAgent":"review"}}]}`, cwd, cwd, cwd, home))
	t.Setenv("LUDEX_TEST_DESCENDANTS", "null")
	envelope, _, failure := Load(context.Background(), 0)
	if failure != nil || envelope.Session.ID != "root" || envelope.Session.DurationMS == nil ||
		*envelope.Session.DurationMS != 120000 || envelope.Session.GitCommit == nil ||
		*envelope.Session.GitCommit != "fixture-commit" ||
		strings.Join(envelope.Warnings, ",") != "session_descendants_unavailable" {
		t.Fatalf("unexpected partial report: %+v, %v", envelope, failure)
	}

	_, _, failure = Load(context.Background(), -1)
	if failure == nil {
		t.Fatal("expected unavailable offset")
	}
	var output bytes.Buffer
	if status := failure.Write(&output); status != 1 {
		t.Fatalf("exit status = %d", status)
	}
	var body struct {
		SchemaVersion int
		Error         DiscoveryError
	}
	if err := json.Unmarshal(output.Bytes(), &body); err != nil || body.SchemaVersion != 1 ||
		body.Error.Code != "session_offset_unavailable" ||
		!strings.HasSuffix(body.Error.Message, "Other indexed Codex session sources found in this checkout: appServer, exec.") {
		t.Fatalf("unexpected error JSON %s: %v", output.String(), err)
	}
}

func TestMetadataHandlesUnknownAndReversedTimes(t *testing.T) {
	first, earlier, invalid := int64(60), int64(0), int64(253402300800)
	reversed := metadata("/project", session.Thread{CreatedAt: &first, UpdatedAt: &earlier})
	if reversed.DurationMS != nil || reversed.UpdatedAt == nil || *reversed.UpdatedAt != "1970-01-01T00:00:00Z" {
		t.Fatalf("unexpected reversed timestamps: %+v", reversed)
	}
	missing := metadata("/project", session.Thread{UpdatedAt: &invalid})
	if missing.CreatedAt != nil || missing.UpdatedAt != nil || missing.DurationMS != nil {
		t.Fatalf("unexpected missing timestamps: %+v", missing)
	}
}

func TestLoadDistinguishesDiscoveryFailureFromPartialReport(t *testing.T) {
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
	t.Setenv("CODEX_HOME", filepath.Join(home, "missing"))
	missing := fmt.Sprintf(`{"id":"elsewhere","cwd":%q,"source":"cli","updatedAt":2}`, filepath.Join(home, "deleted"))
	root := fmt.Sprintf(`{"id":"root","cwd":%q,"source":"cli","updatedAt":1,"gitInfo":{"sha":"indexed-commit"}}`, cwd)
	t.Setenv("LUDEX_TEST_LIST", `{"data":[`+missing+","+root+`]}`)
	t.Setenv("LUDEX_TEST_DESCENDANTS", `{"data":[]}`)
	envelope, _, failure := Load(context.Background(), 0)
	if failure != nil || envelope.Session.GitCommit == nil || *envelope.Session.GitCommit != "indexed-commit" ||
		strings.Join(envelope.Warnings, ",") != "session_scope_indeterminate,session_unreadable" {
		t.Fatalf("unexpected partial report: %+v, %v", envelope, failure)
	}

	for _, tc := range []struct {
		name, variable, value string
		offset                int
	}{
		{"missing Codex", "PATH", filepath.Dir(fixtures), 0},
		{"failed handshake", "LUDEX_TEST_INIT", "null", 0},
		{"failed listing", "LUDEX_TEST_LIST", "null", 0},
		{"indeterminate offset", "LUDEX_TEST_LIST", `{"data":[` + missing + `]}`, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "missing Codex" {
				// Resolve project scope first, with Git available but no Codex.
				git, err := exec.LookPath("git")
				if err != nil {
					t.Fatal(err)
				}
				bin := t.TempDir()
				if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin)
			} else {
				t.Setenv(tc.variable, tc.value)
			}
			_, _, got := Load(context.Background(), tc.offset)
			if got == nil || got.Code != "session_discovery_failed" {
				t.Fatalf("unexpected discovery error: %v", got)
			}
		})
	}
}
