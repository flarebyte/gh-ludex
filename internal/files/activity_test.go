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
	if want := []UnresolvedOperation{{Description: unresolvedShell, Count: 2}}; !reflect.DeepEqual(got.UnresolvedOperations, want) {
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
	if want := []UnresolvedOperation{{Description: unresolvedPatch, Count: 1}, {Description: unresolvedShell, Count: 3}}; !reflect.DeepEqual(got.UnresolvedOperations, want) {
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

func TestAggregateRejectsMalformedAndUnconfirmedOperations(t *testing.T) {
	for _, tc := range []struct {
		name, kind, payload, warning string
	}{
		{"unrelated", "message", `{}`, ""},
		{"malformed command", "exec_command_end", `{`, unresolvedShell},
		{"failed command", "exec_command_end", `{"exit_code":1,"parsed_cmd":[{"type":"read","path":"x"}]}`, unresolvedShell},
		{"unknown exit", "exec_command_end", `{"status":"completed","parsed_cmd":[{"type":"read","path":"x"}]}`, unresolvedShell},
		{"invalid path", "exec_command_end", `{"exit_code":0,"parsed_cmd":[{"type":"read","path":"bad\u0000path"}]}`, unresolvedShell},
		{"malformed patch", "patch_apply_end", `{`, unresolvedPatch},
		{"incomplete patch", "patch_apply_end", `{"status":"pending","success":true}`, unresolvedPatch},
		{"unconfirmed patch", "patch_apply_end", `{"status":"completed","changes":{"x":{"type":"add"}}}`, unresolvedPatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			got := Aggregate(root, []session.Observation{{EventKind: tc.kind, CWD: root, Payload: json.RawMessage(tc.payload)}})
			if len(got.Files) != 0 {
				t.Fatalf("unconfirmed activity: %+v", got.Files)
			}
			var warnings []UnresolvedOperation
			if tc.warning != "" {
				warnings = append(warnings, UnresolvedOperation{Description: tc.warning, Count: 1})
			}
			if len(got.UnresolvedOperations) != len(warnings) ||
				len(warnings) != 0 && got.UnresolvedOperations[0] != warnings[0] {
				t.Fatalf("unexpected unresolved operations: %+v", got.UnresolvedOperations)
			}
		})
	}
}

func TestAggregateLegacyPatchRequiresSuccessAndRecognizedInput(t *testing.T) {
	root := t.TempDir()
	success, failure := true, false
	for _, tc := range []struct {
		name, arguments, wantPath string
		outcome                   *bool
		unresolved                int
	}{
		{"failed", `"*** Begin Patch\n*** Add File: a\n*** End Patch"`, "", &failure, 0},
		{"valid", `"*** Begin Patch\n*** Add File: a\n*** End Patch"`, "a", &success, 0},
		{"not a string", `{}`, "", &success, 1},
		{"bad markers", `"*** Add File: a"`, "", &success, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observation := session.Observation{
				Name: "apply_patch", CWD: root, Arguments: json.RawMessage(tc.arguments), Success: tc.outcome,
			}
			got := Aggregate(root, []session.Observation{observation})
			if len(got.UnresolvedOperations) != tc.unresolved {
				t.Fatalf("unexpected unresolved operations: %+v", got.UnresolvedOperations)
			}
			if tc.wantPath == "" {
				if len(got.Files) != 0 {
					t.Fatalf("unexpected files: %+v", got.Files)
				}
			} else if len(got.Files) != 1 || got.Files[0].Path != tc.wantPath || got.Files[0].EditCount != 1 {
				t.Fatalf("unexpected edit: %+v", got.Files)
			}
		})
	}
}

func TestAggregateStructuredMoveKeepsKnownPathsAlongsideUnknownChanges(t *testing.T) {
	root := t.TempDir()
	payload := json.RawMessage(`{"success":true,"changes":{"old":{"type":"update","move_path":"new"},"unknown":{"type":"unknown"}}}`)
	got := Aggregate(root, []session.Observation{{EventKind: "patch_apply_end", Payload: payload, CWD: root}})
	want := []Activity{{Path: "new", EditCount: 1}, {Path: "old", EditCount: 1}}
	if !reflect.DeepEqual(got.Files, want) || !reflect.DeepEqual(got.UnresolvedOperations, []UnresolvedOperation{{Description: unresolvedPatch, Count: 1}}) {
		t.Fatalf("unexpected move evidence: %+v", got)
	}
}

func TestAggregateLegacyReadOptionsAndWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	failed := false
	for _, tc := range []struct {
		command, wantPath string
		success           *bool
	}{
		{"tail -n 3 notes", "sub/notes", nil},
		{"head -- -notes", "sub/-notes", nil},
		{"cat notes", "", &failed},
		{"tail -n 0 notes", "", nil},
		{"cat", "", nil},
		{"ls notes", "", nil},
		{"cat -n", "", nil},
	} {
		t.Run(tc.command, func(t *testing.T) {
			observation := session.Observation{
				Name: "exec_command", CWD: root, Success: tc.success,
				Arguments: eventPayload(t, map[string]string{"cmd": tc.command, "workdir": filepath.Join(root, "sub")}),
				Output:    json.RawMessage(`"Wall time: 0.05 seconds\nProcess exited with code 0\nOutput:\n"`),
			}
			got := Aggregate(root, []session.Observation{observation})
			if tc.wantPath == "" {
				if len(got.Files) != 0 || len(got.UnresolvedOperations) != 1 {
					t.Fatalf("unexpected activity: %+v", got)
				}
			} else if !reflect.DeepEqual(got.Files, []Activity{{Path: tc.wantPath, ReadCount: 1}}) ||
				len(got.UnresolvedOperations) != 0 {
				t.Fatalf("unexpected read: %+v", got)
			}
		})
	}
}
