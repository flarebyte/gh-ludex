package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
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

type requestBuffer struct{ bytes.Buffer }

func (*requestBuffer) Close() error { return nil }

func TestDescendantsPreservesPagesBeforeCursorLoop(t *testing.T) {
	input := &requestBuffer{}
	server := &Server{input: input, output: bufio.NewScanner(strings.NewReader(
		`{"method":"notification"}
{"id":999,"result":{}}
{"id":1,"result":{"data":[{"id":"child"}],"nextCursor":"page"}}
{"id":2,"result":{"data":[{"id":"grandchild"}],"nextCursor":"page"}}
`))}
	got, err := server.Descendants(context.Background(), "root")
	if err == nil || len(got) != 2 || got[0].ID != "child" || got[1].ID != "grandchild" {
		t.Fatalf("Descendants = %+v, %v", got, err)
	}
	decoder := json.NewDecoder(input)
	for _, cursor := range []string{"", "page"} {
		var request struct {
			Method string
			Params struct {
				AncestorThreadID string
				Cursor           string
				UseStateDBOnly   bool
				SourceKinds      []string
			}
		}
		if err := decoder.Decode(&request); err != nil ||
			request.Method != "thread/list" || request.Params.AncestorThreadID != "root" ||
			request.Params.Cursor != cursor || !request.Params.UseStateDBOnly || request.Params.SourceKinds != nil {
			t.Fatalf("unexpected descendant request: %+v, %v", request, err)
		}
	}
}

func TestServerStartsAndListsIndexedRoots(t *testing.T) {
	t.Setenv("LUDEX_TEST_LIST", `{"data":[{"id":"root","source":"cli"},{"id":"child","source":{"subAgent":"task"}}],"nextCursor":"next"}`)
	server, err := Start(context.Background(), "testdata/codex", false)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	page, err := server.List("start")
	if err != nil || len(page.Data) != 2 || page.NextCursor != "next" ||
		page.Data[0].Source != cliSource || page.Data[1].Source == cliSource {
		t.Fatalf("List = %+v, %v", page, err)
	}
	descendants, err := server.Descendants(context.Background(), "root")
	if err != nil || len(descendants) != 0 {
		t.Fatalf("Descendants = %+v, %v", descendants, err)
	}
}

func TestServerReportsTransportAndRPCFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame string
		want  string
	}{
		{"malformed json", "not JSON", "invalid character"},
		{"invalid source", `{"id":1,"result":{"data":[{"source":true}]}}`, "cannot unmarshal bool"},
		{"rpc error", `{"id":1,"error":{"message":"private"},"result":{}}`, "Codex RPC failed"},
		{"missing data", `{"id":1,"result":{}}`, "missing data"},
		{"missing response", "", "unexpected EOF"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &Server{input: &requestBuffer{}, output: bufio.NewScanner(strings.NewReader(tc.frame))}
			if _, err := server.Descendants(context.Background(), "root"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Descendants error = %v, want %q", err, tc.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Server{}).Descendants(ctx, "root"); err != context.Canceled {
		t.Fatalf("canceled descendants error = %v", err)
	}
}

func TestStartRejectsMissingExecutableAndFailedInitialization(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := Start(context.Background(), missing, false); err == nil {
		t.Fatal("Start accepted a missing executable")
	}
	binary := writeTestExecutable(t, "printf '%s\\n' '{\"id\":1,\"error\":{\"message\":\"private\"}}'")
	if _, err := Start(context.Background(), binary, false); err == nil || err.Error() != "Codex RPC failed" {
		t.Fatalf("Start error = %v", err)
	}
}

func TestVersionRejectsMalformedOutput(t *testing.T) {
	if version, err := Version(context.Background(), "testdata/codex"); err != nil || version != "codex-cli 0.173.0" {
		t.Fatalf("Version = %q, %v", version, err)
	}
	if _, err := Version(context.Background(), writeTestExecutable(t, "printf 'unexpected'")); err == nil {
		t.Fatal("Version accepted malformed output")
	}
}

func writeTestExecutable(t *testing.T, body string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return binary
}

type closedRequest struct{}

func (closedRequest) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (closedRequest) Close() error              { return nil }

func TestListReportsWriteAndScanErrors(t *testing.T) {
	server := &Server{input: closedRequest{}}
	if _, err := server.List(""); err != io.ErrClosedPipe {
		t.Fatalf("request error = %v", err)
	}
	scanner := bufio.NewScanner(strings.NewReader(strings.Repeat("x", 32)))
	scanner.Buffer(make([]byte, 8), 16)
	server = &Server{input: &requestBuffer{}, output: scanner}
	if _, err := server.List(""); err == nil || !strings.Contains(err.Error(), "token too long") {
		t.Fatalf("response error = %v", err)
	}
}

func TestVersionHandlesUnavailableExecutable(t *testing.T) {
	if _, err := Version(context.Background(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("Version accepted a missing executable")
	}
}
