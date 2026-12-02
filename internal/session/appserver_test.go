package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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
