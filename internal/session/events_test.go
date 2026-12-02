package session

import (
	"encoding/json"
	"testing"
)

func TestRolloutRetainsAlternateToolCallAndResultFormats(t *testing.T) {
	evidence := threadEvidence{calls: make(map[string]int)}
	records := []string{
		`{"type":"compacted"}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call","call_id":"patch","name":"apply_patch","input":"recorded patch"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"patch","output":"result","is_error":true}}`,
		`{"type":"response_item","payload":{"type":"local_shell_call","id":"shell","action":{"command":["ls"],"working_directory":"/workspace"}}}`,
		`{"type":"event_msg","timestamp":"2026-01-01T00:00:02Z","payload":{"type":"exec_command_end","call_id":"shell","duration":{"secs":1,"nanos":500000000}}}`,
		`{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"shell","exit_code":0}}`,
		`{"type":"token_usage_record","payload":{"thread_id":"root"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CollabAgentToolCall","tool":"spawn_agent","status":"completed","receiver_thread_ids":["child"]}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CollabAgentToolCall","tool":"wait","status":"in_progress"}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"unhandled"}}}`,
		`{"type":"event_msg","payload":{"type":"collab_waiting_end","statuses":{"child":{"completed":null}}}}`,
	}
	for _, record := range records {
		if !evidence.accept([]byte(record)) {
			t.Fatalf("rejected %s", record)
		}
	}
	if len(evidence.observations) != 5 || evidence.incomplete() {
		t.Fatalf("unexpected observations: %+v", evidence.observations)
	}
	patch, shell := evidence.observations[0], evidence.observations[1]
	if patch.Success == nil || *patch.Success || string(patch.Arguments) != `"recorded patch"` {
		t.Fatalf("lost custom call: %+v", patch)
	}
	if shell.Name != "local_shell" || shell.CWD != "/workspace" || shell.Success == nil ||
		!*shell.Success || shell.DurationMS == nil || *shell.DurationMS != 1500 || shell.EndedAt == nil {
		t.Fatalf("lost local shell evidence: %+v", shell)
	}
	for i, kind := range []string{"token_usage_record", "delegation", "subagent_result"} {
		if evidence.observations[i+2].Kind != kind {
			t.Fatalf("observation %d = %+v, want %s", i+2, evidence.observations[i+2], kind)
		}
	}
}

func TestRolloutRejectsMalformedEvidenceWithoutCreatingObservations(t *testing.T) {
	evidence := threadEvidence{calls: make(map[string]int)}
	for _, record := range []string{
		`{"type":"unknown"}`,
		`{"type":"response_item","payload":4}`,
		`{"type":"inter_agent_communication","payload":{"author":"root"}}`,
		`{"type":"response_item","payload":{"type":"function_call"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"missing-output"}}`,
		`{"type":"response_item","payload":{}}`,
		`{"type":"event_msg","payload":{"type":"item_completed"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CollabAgentToolCall","receiver_thread_ids":7}}}`,
		`{"type":"event_msg","payload":{"type":"patch_apply_begin"}}`,
		`{"type":"event_msg","payload":{"type":"exec_command_end"}}`,
		`{"type":"event_msg","payload":{}}`,
	} {
		if evidence.accept([]byte(record)) {
			t.Errorf("accepted %s", record)
		}
	}
	if len(evidence.observations) != 0 {
		t.Fatalf("unexpected observations: %+v", evidence.observations)
	}
}

func TestLateCommandEvidenceDisputesOnlyConflictingFields(t *testing.T) {
	first := json.RawMessage(`{"command":["ls"],"cwd":"/a","exit_code":0,"source":"shell"}`)
	second := json.RawMessage(`{"command":["pwd"],"cwd":"/b","exit_code":-1,"source":"unified_exec_interaction"}`)
	var conflicts CommandConflicts
	merged := mergeCommandCompletion(first, second, &conflicts)
	if conflicts != (CommandConflicts{Command: true, Directory: true, Outcome: true, Capture: true, Execution: true}) || !conflicts.Any() {
		t.Fatalf("unexpected conflicts: %+v", conflicts)
	}
	completion, ok := (Observation{EventKind: "exec_command_end", Payload: merged}).CommandCompletion()
	if !ok || completion.CWD != "/a" || completion.Command[0] != "ls" {
		t.Fatalf("lost original evidence: %+v", completion)
	}
}

func TestHistoryMarksIncompleteOperations(t *testing.T) {
	// A plan with no matching patch completion is incomplete, even without a tool call.
	evidence := threadEvidence{patchPlans: make(map[string]eventFields)}
	if !evidence.accept([]byte(`{"type":"event_msg","payload":{"type":"patch_apply_begin","call_id":"plan"}}`)) || !evidence.incomplete() {
		t.Fatal("lost incomplete patch plan")
	}
	evidence = threadEvidence{observations: []Observation{{CallID: "unmatched", Output: json.RawMessage(`"orphan output"`)}}}
	if !evidence.incomplete() {
		t.Fatal("lost incomplete result")
	}
}

func TestRecordedDirectoryRejectsNonLocalPaths(t *testing.T) {
	for _, path := range []string{"/dir\x00", "file:///dir%00", "file://other/dir", "file://user@localhost/dir", "file:///dir?", "file:///dir#fragment", "relative"} {
		if result := RecordedDirectory(path); result != "" {
			t.Errorf("RecordedDirectory(%q) = %q", path, result)
		}
	}
}
