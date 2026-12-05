package session

import (
	"context"
	"strings"
	"testing"
)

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
