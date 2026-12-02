package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadHistoryCombinesRecordedOperations(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root","cwd":"/workspace/root","git":{"commit_hash":"0123456789012345678901234567890123456789"}}}
{"type":"turn_context","payload":{"cwd":"/workspace/root/turn"}}
{"type":"response_item","timestamp":"2026-01-01T14:00:00+02:00","payload":{"type":"function_call","name":"exec_command","call_id":"shared","arguments":"{\"cmd\":\"cat note.txt\",\"workdir\":\"/workspace/root/operation\"}"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"shared","output":"fixture output"}}
not JSON
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"shared","command":["cat","note.txt"],"cwd":"file:///workspace/root/observed","status":"completed","exit_code":0}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":"apply","changes":{"note.txt":{"type":"update","unified_diff":"fixture"}},"status":"completed"}}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"failed","changes":{},"success":true,"status":"failed"}}
`)
	child := fixtureThread(t, home, "child", "root", `
{"type":"session_meta","payload":{"id":"child","cwd":"/workspace/child","agent_role":"worker"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"shared","output":"child output","success":true}}
{"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"shared","arguments":"{\"cmd\":\"cat sibling.txt\"}"}}
`)
	grandchild := fixtureThread(t, home, "grandchild", "child", `
{"type":"session_meta","payload":{"id":"grandchild"}}
{"type":"event_msg","payload":{"type":"token_count","info":null}}
`)
	other := fixtureThread(t, home, "other", "unrelated", `
{"type":"session_meta","payload":{"id":"other"}}
{"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"unrelated"}}
`)
	history := LoadHistory(context.Background(), home, root, []Thread{grandchild, other, child})
	if len(history.Observations) != 5 || !slices.Equal(history.Warnings, []string{"history_record_skipped", "descendant_lineage_incomplete"}) {
		t.Fatalf("unexpected evidence: %+v, warnings %v", history.Observations, history.Warnings)
	}
	if history.GitCommit == nil || *history.GitCommit != "0123456789012345678901234567890123456789" {
		t.Fatal("root Git commit missing")
	}
	first := history.Observations[0]
	if first.ThreadID != "root" || first.CallID != "shared" || first.EventKind != "exec_command_end" ||
		first.CWD != "/workspace/root/observed" || first.Success == nil || !*first.Success ||
		first.Timestamp == nil || first.Timestamp.String() != "2026-01-01 12:00:00 +0000 UTC" ||
		!json.Valid(first.Arguments) || string(first.Output) != `"fixture output"` {
		t.Fatalf("unexpected command evidence: %+v", first)
	}
	patch := history.Observations[1]
	if patch.Kind != "patch_apply_end" || patch.CWD != "/workspace/root/turn" || patch.Success == nil || !*patch.Success {
		t.Fatalf("unexpected patch evidence: %+v", patch)
	}
	failed := history.Observations[2]
	if failed.Success == nil || *failed.Success {
		t.Fatalf("failed operation lacks failure: %+v", failed)
	}
	spawn := history.Observations[3]
	if spawn.ThreadID != "child" || spawn.CallID != first.CallID || spawn.AgentRole != "worker" ||
		spawn.CWD != "/workspace/child" || spawn.Success == nil || !*spawn.Success {
		t.Fatalf("unexpected child evidence: %+v", spawn)
	}
	if history.Observations[4].ThreadID != "grandchild" || history.Observations[4].Kind != "token_count" {
		t.Fatal("lost nested descendant observation")
	}
}

func TestLoadHistoryHandlesMissingAndOversizedRecords(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root"}}
`+strings.Repeat("x", maxRecordBytes)+`
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"good","status":"completed"}}
`)
	child := Thread{ID: "child", ParentThreadID: "root", Path: filepath.Join(home, "sessions", "missing.jsonl")}
	history := LoadHistory(context.Background(), home, root, []Thread{child})
	if len(history.Observations) != 1 || !slices.Equal(history.Warnings, []string{"history_record_skipped", "descendant_history_unreadable"}) {
		t.Fatalf("unexpected partial evidence: %+v", history)
	}
	root.Path = child.Path
	history = LoadHistory(context.Background(), home, root, []Thread{child})
	if len(history.Observations) != 0 || !slices.Equal(history.Warnings, []string{"session_history_unreadable"}) {
		t.Fatalf("unexpected unreadable history report: %+v", history)
	}
}

func fixtureHome(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sessions"), 0700); err != nil {
		t.Fatal(err)
	}
	return root
}

func fixtureThread(t *testing.T, home, id, parent, records string) Thread {
	t.Helper()
	path := filepath.Join(home, "sessions", id+".jsonl")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(records)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return Thread{ID: id, ParentThreadID: parent, Path: path}
}

func TestLoadHistoryUsesPatchPlanOnlyAfterSuccessAndSkipsInheritedPrefix(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root"}}
{"type":"event_msg","payload":{"type":"patch_apply_begin","call_id":"legacy","changes":{"note.txt":{"type":"add","content":"fixture"}}}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"legacy","success":true}}
{"type":"event_msg","payload":{"type":"patch_apply_begin","call_id":"failure","changes":{"skip.txt":{"type":"add","content":"fixture"}}}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"failure","success":false}}
`)
	child := fixtureThread(t, home, "child", "root", `
{"type":"session_meta","payload":{"id":"child","parent_thread_id":"root","subagent_history_start_ordinal":4}}
{"ordinal":3,"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"inherited","success":true}}
{"ordinal":4,"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"own","success":true}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"unattributable","success":true}}
`)
	history := LoadHistory(context.Background(), home, root, []Thread{child})
	if len(history.Observations) != 3 || !slices.Equal(history.Warnings, []string{"history_record_skipped"}) {
		t.Fatalf("unexpected patch evidence: %+v", history)
	}
	legacy := history.Observations[0]
	if legacy.CallID != "legacy" || !strings.Contains(string(legacy.Payload), `"note.txt"`) {
		t.Fatalf("missing legacy begin evidence: %+v", legacy)
	}
	failed := history.Observations[1]
	if failed.CallID != "failure" || strings.Contains(string(failed.Payload), `"skip.txt"`) {
		t.Fatalf("included failed patch paths: %+v", failed)
	}
	if history.Observations[2].CallID != "own" {
		t.Fatal("included inherited or unattributable activity")
	}
}

func TestLoadHistoryRejectsConflictingDescendantBranch(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `{"type":"session_meta","payload":{"id":"root","git":false}}`)
	child := fixtureThread(t, home, "child", "root", `
{"type":"session_meta","payload":{"id":"child","parent_thread_id":"other"}}
{"type":"event_msg","payload":{"type":"token_count"}}
`)
	grandchild := fixtureThread(t, home, "grandchild", "child", `
{"type":"session_meta","payload":{"id":"grandchild"}}
{"type":"event_msg","payload":{"type":"token_count"}}
`)
	if !Readable(home, root) {
		t.Fatal("an optional field must not invalidate readable session identity")
	}
	history := LoadHistory(context.Background(), home, root, []Thread{grandchild, child})
	if len(history.Observations) != 0 || !slices.Equal(history.Warnings, []string{"history_record_skipped", "descendant_lineage_incomplete"}) {
		t.Fatalf("accepted contradictory descendant lineage: %+v", history)
	}
}

func TestLoadHistoryDoesNotReusePreviousTurnDirectory(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root","cwd":"/workspace/root"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"first"}}
{"type":"turn_context","payload":{"turn_id":"first","cwd":"/workspace/root/first"}}
{"type":"event_msg","payload":{"type":"task_complete","turn_id":"first"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"second"}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"edit","turn_id":"second","success":true,"changes":{"relative":{"type":"update"}}}}
{"type":"turn_context","payload":{"turn_id":"second","cwd":"file:///workspace/root/second?ambiguous=true"}}
{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"ambiguous-uri","turn_id":"second","success":true}}
`)
	history := LoadHistory(context.Background(), home, root, nil)
	if len(history.Observations) != 7 || history.Observations[4].CWD != "" || history.Observations[6].CWD != "" {
		t.Fatalf("edit used an unrelated or ambiguous working directory: %+v", history.Observations)
	}
}

func TestLoadHistoryDistinguishesCollaborationResults(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root"}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CollabAgentToolCall","tool":"wait","status":"completed","receiver_thread_ids":["child"],"agents_states":{"child":"running"}}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CollabAgentToolCall","tool":"wait","status":"completed","receiver_thread_ids":["child"],"agents_states":{"child":{"completed":"private fixture answer"}}}}}
{"type":"inter_agent_communication","payload":{"author":"/root/worker","recipient":"/root","trigger_turn":false,"content":"private fixture message"}}
`)
	history := LoadHistory(context.Background(), home, root, nil)
	if len(history.Warnings) != 0 || len(history.Observations) != 2 ||
		history.Observations[0].Kind != "subagent_result" || history.Observations[1].Kind != "subagent_message" ||
		len(history.Observations[0].Payload) != 0 || len(history.Observations[1].Payload) != 0 {
		t.Fatalf("unexpected collaboration evidence: %+v", history)
	}
}

func TestLoadHistoryKeepsModelFromCallTurn(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root","cwd":"/workspace"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"first"}}
{"type":"turn_context","payload":{"turn_id":"first","cwd":"/workspace","model":"gpt-5"}}
{"type":"response_item","payload":{"type":"function_call","call_id":"1","name":"exec_command","arguments":"{\"cmd\":\"printf fixture\"}"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"second"}}
{"type":"turn_context","payload":{"turn_id":"second","cwd":"/workspace","model":"different-model"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"1","output":"fixture"}}
{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"2","turn_id":"first","exit_code":0}}
`)
	history := LoadHistory(context.Background(), home, root, nil)
	if len(history.Observations) != 6 || history.Observations[2].Model != "gpt-5" || history.Observations[5].Model != "" {
		t.Fatalf("model attributed to wrong turn: %+v", history.Observations)
	}
}

func TestLoadHistoryDetectsConflictingCommandEvidence(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `
{"type":"session_meta","payload":{"id":"root"}}
{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"shared","command":["echo"],"exit_code":0}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"shared","exit_code":0,"aggregated_output":"abc"}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"shared","exit_code":1,"aggregated_output":"xyz"}}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"shared","output":"abc"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"shared","output":"xyz"}}
`)
	history := LoadHistory(context.Background(), home, root, nil)
	if len(history.Observations) != 1 {
		t.Fatalf("duplicate command observations: %+v", history.Observations)
	}
	got := history.Observations[0]
	if !got.ConflictingOutput || !got.CommandConflicts.Outcome || !got.CommandConflicts.Capture || !strings.Contains(string(got.Payload), `"aggregated_output":"abc"`) ||
		string(got.Output) != `"abc"` {
		t.Fatalf("command evidence was replaced or lacked a diagnostic: %+v", got)
	}
}

func TestLoadHistoryDisputesCompletionVersusDeclineInEitherOrder(t *testing.T) {
	home := fixtureHome(t)
	declined := `{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"same","status":"declined"}}`
	completed := `{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"same","status":"completed"}}`
	for _, pair := range [][]string{{declined, completed}, {completed, declined}} {
		root := fixtureThread(t, home, "root", "", `{"type":"session_meta","payload":{"id":"root"}}`+"\n"+strings.Join(pair, "\n"))
		history := LoadHistory(context.Background(), home, root, nil)
		if len(history.Observations) != 1 || !history.Observations[0].CommandConflicts.Execution {
			t.Fatalf("contradictory execution remained established: %+v", history)
		}
	}
}

func TestHistorySkipsConflictingAndEphemeralIndexRows(t *testing.T) {
	selected, incomplete := descendantThreads("root", []Thread{
		{ID: "valid", ParentThreadID: "root"},
		{ID: "unparented"},
		{ID: "external", Ephemeral: true, ParentThreadID: "root"},
		{ID: "conflict", ParentThreadID: "root", Path: "/one"},
		{ID: "conflict", ParentThreadID: "root", Path: "/two"},
		{ID: "grandchild", ParentThreadID: "conflict"},
	})
	if !incomplete || len(selected) != 1 || selected[0].ID != "valid" {
		t.Fatalf("unexpected lineage: %+v, incomplete %v", selected, incomplete)
	}
}

func TestHistoryReportsCanceledReadAndWrongIdentity(t *testing.T) {
	home := fixtureHome(t)
	root := fixtureThread(t, home, "root", "", `{"type":"session_meta","payload":{"id":"root"}}
{"type":"event_msg","payload":{"type":"turn_started"}}`)
	child := fixtureThread(t, home, "child", "root", `{"type":"session_meta","payload":{"id":"child"}}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	history := LoadHistory(ctx, home, root, []Thread{child})
	if len(history.Observations) != 0 || !slices.Equal(history.Warnings, []string{"history_limit_reached"}) {
		t.Fatalf("unexpected canceled history: %+v", history)
	}
	root.ID = "wrong"
	history = LoadHistory(context.Background(), home, root, nil)
	if !slices.Equal(history.Warnings, []string{"session_history_unreadable"}) {
		t.Fatalf("unexpected mismatched history: %+v", history)
	}
}
