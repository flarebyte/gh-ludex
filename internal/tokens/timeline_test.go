package tokens

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/flarebyte/gh-ludex/internal/session"
)

func TestTimelineKeepsLateActivityAndChildUsageSeparate(t *testing.T) {
	at := func(ms int) *time.Time {
		value := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(ms) * time.Millisecond)
		return &value
	}
	yes := true
	read := json.RawMessage(`{"parsed_cmd":[{"type":"read"}]}`)
	observations := []session.Observation{
		{ThreadID: "root", TurnID: "root-1", Kind: "task_started", Timestamp: at(0)},
		{ThreadID: "root", TurnID: "root-1", EventKind: "exec_command_end", CallID: "shared", StartedAt: at(500),
			EndedAt: at(2000), Timestamp: at(500), Success: &yes, Payload: read},
		{ThreadID: "root", TurnID: "root-1", Kind: "token_usage_record", Timestamp: at(1500),
			Payload: json.RawMessage(`{"thread_id":"root","response_id":"r","usage":{"input_tokens":10}}`)},
		{ThreadID: "root", TurnID: "root-1", Kind: "function_call", Name: "run_command", CallID: "unknown", Timestamp: at(2500)},
		{ThreadID: "root", TurnID: "root-1", Kind: "token_usage_record", Timestamp: at(3000),
			Payload: json.RawMessage(`{"thread_id":"root","response_id":"r2","usage":{"output_tokens":2}}`)},
		{ThreadID: "child", TurnID: "child-1", Kind: "task_started", AgentRole: "worker", Timestamp: at(200)},
		{ThreadID: "child", TurnID: "child-1", Kind: "token_usage_record", AgentRole: "worker", Timestamp: at(1000),
			Payload: json.RawMessage(`{"thread_id":"child","response_id":"r","usage":{"input_tokens":7}}`)},
	}
	timeline := buildTimeline("root", observations)
	if len(timeline.rows) != 5 || len(timeline.turns) != 2 {
		t.Fatalf("unexpected timeline: %+v", timeline)
	}
	child, root, readRow, unknown, later := timeline.rows[0], timeline.rows[1], timeline.rows[2], timeline.rows[3], timeline.rows[4]
	if child.Agent != "worker" || child.ThreadID != "child" || child.Turn == nil || *child.Turn != 1 {
		t.Fatalf("wrong child identity: %+v", child)
	}
	requireCount(t, child.InputTokens, 7)
	requireCount(t, root.InputTokens, 10)
	requireCount(t, root.DurationMS, 1500)
	if readRow.Type != "read" || readRow.InputTokens != nil {
		t.Fatalf("unexpected late activity: %+v", readRow)
	}
	requireCount(t, readRow.DurationMS, 1500)
	if unknown.Type != "unknown_command" || unknown.DurationMS != nil || unknown.InputTokens != nil {
		t.Fatalf("unexpected unresolved activity: %+v", unknown)
	}
	requireCount(t, later.OutputTokens, 2)
	if later.DurationMS != nil {
		t.Fatalf("later request inferred a duration: %+v", later)
	}
}

func TestTimelinePreservesRateOnlyAndExactRequestBoundaries(t *testing.T) {
	timestamp := func(s int) *time.Time {
		value := time.Date(2026, 1, 1, 12, 0, s, 0, time.UTC)
		return &value
	}
	observations := []session.Observation{
		{ThreadID: "legacy", Kind: "task_started", TurnID: "turn", Timestamp: timestamp(0)},
		{ThreadID: "legacy", Kind: "token_count", Timestamp: timestamp(1), Payload: json.RawMessage(`{"info":null}`)},
		{ThreadID: "legacy", Kind: "token_count", Timestamp: timestamp(2), Payload: json.RawMessage(`{"info":{"last_token_usage":{"input_tokens":5}}}`)},
		{ThreadID: "modern", Kind: "task_started", TurnID: "turn", Timestamp: timestamp(0)},
		{ThreadID: "modern", Kind: "token_usage_record", TurnID: "turn", Timestamp: timestamp(1),
			Payload: json.RawMessage(`{"thread_id":"modern","response_id":"unknown"}`)},
		{ThreadID: "modern", Kind: "token_usage_record", TurnID: "turn", Timestamp: timestamp(3),
			Payload: json.RawMessage(`{"thread_id":"modern","response_id":"measured","usage":{"input_tokens":2}}`)},
	}
	got := buildTimeline("legacy", observations)
	if len(got.rows) != 3 || !got.rows[0].Request || got.rows[0].InputTokens != nil ||
		got.rows[1].ThreadID != "legacy" || got.rows[2].DurationMS != nil {
		t.Fatalf("unexpected rows: %+v", got.rows)
	}
	requireCount(t, got.rows[1].InputTokens, 5)
}

func TestChartCarriesPartialUsageAndContextOnlyTurns(t *testing.T) {
	observations := []session.Observation{
		{ThreadID: "root", Kind: "task_started", TurnID: "one"},
		{ThreadID: "root", Kind: "token_usage_record", TurnID: "one",
			Payload: json.RawMessage(`{"thread_id":"root","response_id":"measured","usage":{"input_tokens":2,"output_tokens":3},"thread_token_usage":{"input_tokens":2,"output_tokens":3}}`)},
		{ThreadID: "root", Kind: "token_count", TurnID: "one",
			Payload: json.RawMessage(`{"info":{"total_token_usage":{"input_tokens":4,"output_tokens":3}}}`)},
		{ThreadID: "root", Kind: "turn_context", TurnID: "two"},
	}
	timeline := buildTimeline("root", observations)
	turns := chartTurns(Report{Rows: timeline.rows, Turns: timeline.turns})
	if len(turns) != 2 || turns[0].input.value() != nil || turns[1].input.value() != nil || turns[1].output.value() != nil {
		t.Fatalf("expected gaps for partial input and context-only turn: %+v", turns)
	}
	requireCount(t, turns[0].output.value(), 3)
	requireCount(t, timeline.rows[0].InputTokens, 2)
}
