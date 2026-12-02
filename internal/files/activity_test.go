package files

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/flarebyte/gh-ludex/internal/session"
)

func TestAggregateCountsNormalizedEvidenceAcrossThreads(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "checkout")
	if err := os.MkdirAll(filepath.Join(root, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "outside.txt")
	if err := os.WriteFile(outside, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	cwdURI := (&url.URL{Scheme: "file", Path: filepath.Join(root, "child")}).String()
	observations := []session.Observation{
		{
			ThreadID: "root", CallID: "read", EventKind: "exec_command_end",
			CWD:     filepath.Join(root, "child"),
			Payload: json.RawMessage(`{"exit_code":0,"parsed_cmd":[{"type":"read","path":"../empty.txt"},{"type":"read","path":".././empty.txt"}]}`),
		},
		{
			ThreadID: "root", CallID: "edit", EventKind: "patch_apply_end", CWD: root,
			Payload: json.RawMessage(`{"status":"completed","success":true,"changes":{"empty.txt":{"type":"update"},"removed.txt":{"type":"delete"},"child":{"type":"update"}}}`),
		},
		{
			ThreadID: "child", CallID: "read", EventKind: "exec_command_end",
			Payload: eventPayload(t, map[string]any{
				"cwd": cwdURI, "status": "completed", "exit_code": 0,
				"parsed_cmd": []session.CommandAction{{Type: "read", Path: "../empty.txt"}, {Type: "read", Path: outside}, {Type: "unknown"}},
			}),
		},
		{
			ThreadID: "root", CallID: "failed", EventKind: "patch_apply_end", CWD: root,
			Payload: json.RawMessage(`{"status":"failed","success":false,"changes":{"failed.txt":{"type":"add"}}}`),
		},
		{
			ThreadID: "child", CallID: "unknown-cwd", EventKind: "exec_command_end",
			Payload: json.RawMessage(`{"exit_code":0,"parsed_cmd":[{"type":"read","path":"unknown.txt"}]}`),
		},
	}
	zero, three := int64(0), int64(3)
	want := []Activity{
		{Path: outside, ReadCount: 1, SizeBytes: &three},
		{Path: "child", EditCount: 1},
		{Path: "empty.txt", ReadCount: 2, EditCount: 1, SizeBytes: &zero},
		{Path: "removed.txt", EditCount: 1},
	}
	got := Aggregate(root, observations)
	if !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("activity = %+v, want %+v", got.Files, want)
	}
	if want := []UnresolvedOperation{{unresolvedShell}, {unresolvedShell}}; !reflect.DeepEqual(got.UnresolvedOperations, want) {
		t.Fatalf("unresolved = %+v, want %+v", got.UnresolvedOperations, want)
	}
	if repeated := Aggregate(root, observations); !reflect.DeepEqual(got, repeated) {
		t.Fatalf("activity changed across identical invocations: %+v, %+v", got, repeated)
	}
}

func TestAggregateRecognizesOnlyProvenLegacyOperations(t *testing.T) {
	root := t.TempDir()
	success := true
	observations := []session.Observation{
		{
			Name: "exec_command", Arguments: json.RawMessage(`{"cmd":"cat -- ./a.txt a.txt"}`), CWD: root,
			Output: json.RawMessage(`"Chunk ID: 17\nWall time: 0.05 seconds\nProcess exited with code 0\nFinal output:\n"`),
		},
		{
			Name: "exec_command", Arguments: json.RawMessage(`{"cmd":"cat b.txt > generated.txt"}`), CWD: root,
			Output: json.RawMessage(`"Chunk ID: 17\nWall time: 0.05 seconds\nProcess exited with code 0\nFinal output:\n"`),
		},
		{
			Name: "exec_command", Arguments: json.RawMessage(`{"cmd":"cat unknown.txt"}`), CWD: root,
			Output: json.RawMessage(`"fake output\nProcess exited with code 0\n"`),
		},
		{
			Name: "exec_command", Arguments: json.RawMessage(`{"cmd":"cat missing.txt"}`), CWD: root,
			Success: &success,
			Output:  json.RawMessage(`"Wall time: 0.05 seconds\nProcess exited with code 1\nOutput:\n"`),
		},
		{
			Name: "apply_patch", EventKind: "patch_apply_end", CWD: root,
			Payload:   json.RawMessage(`{"success":true}`),
			Arguments: json.RawMessage(`"*** Begin Patch\n*** Update File: a.txt\n*** Move to: moved.txt\n@@\n-old\n+new\n*** End Patch"`),
		},
		{
			Name: "apply_patch", CWD: root,
			Arguments: json.RawMessage(`"*** Begin Patch\n*** Add File: unsure.txt\n+content\n*** End Patch"`),
		},
	}
	got := Aggregate(root, observations)
	want := []Activity{{Path: "a.txt", ReadCount: 1, EditCount: 1}, {Path: "moved.txt", EditCount: 1}}
	if !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("activity = %+v, want %+v", got.Files, want)
	}
	if want := []UnresolvedOperation{{unresolvedPatch}, {unresolvedShell}, {unresolvedShell}, {unresolvedShell}}; !reflect.DeepEqual(got.UnresolvedOperations, want) {
		t.Fatalf("unresolved = %+v, want %+v", got.UnresolvedOperations, want)
	}
}

func eventPayload(t *testing.T, payload any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
