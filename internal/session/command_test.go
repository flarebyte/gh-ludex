package session

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCommandCompletionDecodesSharedFields(t *testing.T) {
	observation := Observation{EventKind: "exec_command_end", Payload: json.RawMessage(`{
		"command":["cat","note.md"],"cwd":"file:///project","status":"completed","exit_code":0,
		"aggregated_output":"","parsed_cmd":[{"type":"read","path":"note.md"}]
	}`)}
	got, ok := observation.CommandCompletion()
	if !ok || !reflect.DeepEqual(got.Command, []string{"cat", "note.md"}) ||
		got.CWD != "file:///project" || got.Status != "completed" || got.ExitCode == nil || *got.ExitCode != 0 ||
		got.AggregatedOutput == nil || *got.AggregatedOutput != "" ||
		!reflect.DeepEqual(got.Actions, []CommandAction{{Type: "read", Path: "note.md"}}) {
		t.Fatalf("unexpected completion: %+v, valid %v", got, ok)
	}
	observation.Payload = json.RawMessage(`{"parsed_cmd":`)
	if _, ok := observation.CommandCompletion(); ok {
		t.Fatal("accepted malformed completion")
	}
	observation.EventKind = "patch_apply_end"
	if _, ok := observation.CommandCompletion(); ok {
		t.Fatal("accepted patch as command completion")
	}
}

func TestCommandArgumentsDecodesTextArgvAndDirectory(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  CommandArguments
	}{
		{`{"cmd":"cat a","command":["ignored"],"workdir":"/one","working_directory":"/two"}`, CommandArguments{Text: "cat a", CWD: "/one"}},
		{`{"command":"cat b","working_directory":"/two"}`, CommandArguments{Text: "cat b", CWD: "/two"}},
		{`{"command":["cat","two files"]}`, CommandArguments{Argv: []string{"cat", "two files"}}},
		{`{"cmd":123}`, CommandArguments{}},
	} {
		observation := Observation{Arguments: json.RawMessage(tc.input)}
		if got := observation.CommandArguments(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("CommandArguments for %s = %+v, want %+v", tc.input, got, tc.want)
		}
	}
}

func TestShellToolRecognizesRecordedCommandNames(t *testing.T) {
	for _, name := range []string{"exec_command", "shell_command", "shell", "local_shell", "run_command"} {
		if !ShellTool(name) {
			t.Errorf("did not recognize shell tool %q", name)
		}
	}
	for _, name := range []string{"apply_patch", "write_stdin", "read_file", ""} {
		if ShellTool(name) {
			t.Errorf("misidentified %q as a shell tool", name)
		}
	}
}
