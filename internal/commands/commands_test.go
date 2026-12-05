package commands

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/session"
)

func value[T comparable](t *testing.T, got *T, want T) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func raw(v any) json.RawMessage {
	result, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return result
}

func frame(body string) string {
	return "Chunk ID: a1b2\nWall time: 0.0010 seconds\nProcess exited with code 0\nOriginal token count: 99\nOutput:\n" + body
}

func event(id, thread string, full *string, body *string) session.Observation {
	o := session.Observation{
		ThreadID: thread, CallID: id, EventKind: "exec_command_end", Name: "exec_command",
		Model: "gpt-5.4",
		Payload: raw(session.CommandCompletion{Command: []string{"printf", "%s", "one two"}, Status: "completed",
			CWD: "file:///app", AggregatedOutput: full}),
	}
	if body != nil {
		o.Output = raw(frame(*body))
	}
	return o
}

func TestBuildDistinctExecutionsAndOutput(t *testing.T) {
	full := strings.Repeat("a", 1000)
	short := strings.Repeat("a", 200)
	body := short + "…150 tokens truncated…" + short
	root := event("exec", "root", &full, &body)
	child := event("exec", "child", nil, &body)
	child.Model, child.AgentRole = "unknown", "worker"
	grandchild := event("exec", "grandchild", nil, nil)
	empty := ""
	repeated := event("second", "root", &empty, &empty)
	intention := session.Observation{ThreadID: "root", CallID: "intention", Name: "exec_command", Arguments: raw(map[string]string{"cmd": "touch sentinel"})}
	reported := Build(context.Background(), report.Envelope{}, session.History{
		Observations: []session.Observation{root, root, child, grandchild, repeated, intention},
	})
	if len(reported.Commands) != 4 {
		t.Fatalf("execution count = %d, want 4", len(reported.Commands))
	}
	first := reported.Commands[0]
	if !slices.Equal(first.CommandNames, []string{"printf"}) {
		t.Fatalf("command names = %v, want [printf]", first.CommandNames)
	}
	if first.Command != "printf %s 'one two'" || first.CWD != "/app" || first.ThreadID != "root" {
		t.Fatalf("first execution = %+v", first)
	}
	value(t, first.OutputBytes, 1000)
	value(t, first.ModelOutputBytes, 400)
	value(t, first.RetainedPercent, 40)
	value(t, first.Truncated, true)
	value(t, first.CapturedOutputTokensEstimate, 1)
	second := reported.Commands[1]
	value(t, second.AgentRole, "worker")
	value(t, second.ModelOutputBytes, 400)
	value(t, second.Truncated, true)
	if second.OutputBytes != nil || second.RetainedPercent != nil || second.CapturedOutputTokensEstimate != nil {
		t.Fatalf("unknown evidence was measured: %+v", second)
	}
	if reported.Commands[2].ModelOutputBytes != nil || !slices.Contains(reported.Warnings, "command_output_incomplete") {
		t.Fatalf("missing evidence was measured: %+v", reported)
	}
	last := reported.Commands[3]
	value(t, last.OutputBytes, 0)
	value(t, last.ModelOutputBytes, 0)
	value(t, last.Truncated, false)
	value(t, last.CapturedOutputTokensEstimate, 0)
	if last.RetainedPercent != nil {
		t.Fatal("zero denominator produced a retained percentage")
	}
	encoded, err := json.Marshal(reported)
	if err != nil || strings.Contains(string(encoded), short) {
		t.Fatal("JSON contained raw output")
	}
}

func TestRetentionEvidenceAndFraming(t *testing.T) {
	full, body := "é", "é \n"
	conflict := event("conflict", "root", &full, &body)
	conflict.Output = raw([]any{map[string]string{"type": "input_text", "text": frame(body)}})
	capped := "head" + persistedOutputMarker + "tail"
	notice := "ordinary text says 42 tokens truncated"
	capObservation := event("capped", "root", &capped, &notice)
	fallback := session.Observation{
		ThreadID: "root", CallID: "legacy", Name: "shell_command",
		Arguments: raw(map[string]string{"command": "printf x"}),
		Output:    raw(frame("x")),
	}
	unframed := event("unframed", "root", &full, nil)
	unframed.Output = raw("body only")
	reported := Build(context.Background(), report.Envelope{}, session.History{
		Observations: []session.Observation{conflict, capObservation, fallback, unframed},
	})
	if len(reported.Commands) != 4 {
		t.Fatalf("rows = %+v", reported.Commands)
	}
	first := reported.Commands[0]
	value(t, first.OutputBytes, 2)
	value(t, first.ModelOutputBytes, 4)
	if first.Truncated != nil || first.RetainedPercent != nil || !slices.Contains(reported.Warnings, "command_output_conflict") {
		t.Fatalf("conflicting evidence was measured: %+v", reported)
	}
	second := reported.Commands[1]
	value(t, second.ModelOutputBytes, int64(len(notice)))
	if second.OutputBytes != nil || second.Truncated != nil {
		t.Fatalf("persistence truncation implied command/model bytes: %+v", second)
	}
	if reported.Commands[2].Command != "printf x" || reported.Commands[2].Outcome != "completed" {
		t.Fatalf("legacy result not recognized: %+v", reported.Commands[2])
	}
	if reported.Commands[3].ModelOutputBytes != nil {
		t.Fatal("unframed text was assumed to be model output")
	}
}

func TestEstimateCapturedTokens(t *testing.T) {
	for text, want := range map[string]int{
		"": 0, "Hello, world!": 4, "こんにちは世界": 1, "café naïve — 深圳": 4,
		"😀🚀": 2, "a12_b=3": 5, "e\u0301clair": 1,
		"  \n\t": 0, "first" + persistedOutputMarker + "last": 2,
		strings.Repeat("x", 65536): 1,
	} {
		if got := estimateCapturedTokens(text); got != want {
			t.Fatalf("estimate for input with %d bytes = %d, want %d", len(text), got, want)
		}
	}
}

func TestExecutionEvidenceExcludesInteractionsAndDeclines(t *testing.T) {
	interaction := session.Observation{
		ThreadID: "root", CallID: "poll", EventKind: "exec_command_end",
		Payload: raw(session.CommandCompletion{Command: []string{"sh"}, Status: "completed", Source: "unified_exec_interaction"}),
	}
	declined := session.Observation{
		ThreadID: "root", CallID: "declined", EventKind: "exec_command_end",
		Payload: raw(session.CommandCompletion{Command: []string{"sh"}, Status: "declined"}),
	}
	outcome := session.Observation{
		ThreadID: "root", CallID: "failed", Name: "exec_command", Arguments: raw(map[string]string{"cmd": "printf x"}),
		Output: raw("Wall time: 0.1 seconds\nProcess exited with code 4\nFinal output:\nx"),
	}
	active := session.Observation{
		ThreadID: "root", CallID: "active", Name: "exec_command", Arguments: raw(map[string]string{"cmd": "printf y"}),
		Output: raw("Wall time: 0.1 seconds\nProcess running with session ID 5\nOutput:\ny"),
	}
	reported := Build(context.Background(), report.Envelope{}, session.History{
		Observations: []session.Observation{interaction, declined, outcome, active},
	})
	if len(reported.Commands) != 2 || reported.Commands[0].Outcome != "failed" || reported.Commands[1].Outcome != "in_progress" {
		t.Fatalf("unexpected executions: %+v", reported.Commands)
	}
}

func TestBuildKeepsIndependentEvidenceAroundCaptureConflicts(t *testing.T) {
	full, sameSize := "abc", "xyz"
	conflict := event("same-size", "root", &full, &sameSize)
	failed := event("failure", "root", &full, &sameSize)
	failed.Payload = json.RawMessage(`{"status":"failed","exit_code":-1,"command":["echo"],"aggregated_output":"diagnostic"}`)
	duplicate := event("duplicate", "root", &full, &full)
	duplicate.ConflictingOutput = true
	duplicate.CommandConflicts.Outcome = true
	reported := Build(context.Background(), report.Envelope{}, session.History{
		Observations: []session.Observation{conflict, failed, duplicate},
	})
	if len(reported.Commands) != 3 {
		t.Fatalf("unexpected count: %+v", reported)
	}
	first, second, third := reported.Commands[0], reported.Commands[1], reported.Commands[2]
	value(t, first.OutputBytes, 3)
	value(t, first.ModelOutputBytes, 3)
	if first.RetainedPercent != nil || first.Truncated != nil || second.OutputBytes != nil || third.ModelOutputBytes != nil || third.Outcome != "" ||
		!slices.Contains(reported.Warnings, "command_output_conflict") ||
		!slices.Contains(reported.Warnings, "command_record_conflict") {
		t.Fatalf("overstated evidence: %+v", reported)
	}
	value(t, third.OutputBytes, 3)
}

func TestCaptureOmissionMarkerIsNotMeasuredAsText(t *testing.T) {
	body := "hé\n... 5000 bytes omitted ...\ntail"
	reported := Build(context.Background(), report.Envelope{}, session.History{
		Observations: []session.Observation{event("capture", "root", &body, &body)},
	})
	row := reported.Commands[0]
	value(t, row.ModelOutputBytes, 7)
	value(t, row.Truncated, true)
	if row.OutputBytes != nil || row.RetainedPercent != nil {
		t.Fatalf("capture omission established a full size: %+v", row)
	}
}

func TestExecutionDisputesDoNotChooseFirstRecord(t *testing.T) {
	a := event("same", "root", nil, nil)
	a.CommandConflicts.Execution = true
	legacy := session.Observation{
		ThreadID: "root", CallID: "legacy", Name: "exec_command",
		Arguments: raw(map[string]string{"cmd": "printf x"}),
		Output:    raw(frame("x")), ConflictingOutput: true,
	}
	for _, use := range [][]session.Observation{{a, legacy}, {legacy, a}} {
		got := Build(context.Background(), report.Envelope{}, session.History{Observations: use})
		if len(got.Commands) != 0 || !slices.Contains(got.Warnings, "command_record_conflict") {
			t.Fatalf("disputed execution was emitted: %+v", got)
		}
	}
}

func TestBuildBoundsEscapedCommandRows(t *testing.T) {
	first := event("first", "root", nil, nil)
	oversized := event("second", "root", nil, nil)
	oversized.Arguments = raw(map[string]string{"cmd": strings.Repeat("<", 100)})
	history := session.History{Observations: []session.Observation{first, oversized}}
	small := Build(context.Background(), report.Envelope{}, session.History{Observations: history.Observations[:1]})
	limit := len(raw(small.Commands[0])) + 200
	got := build(context.Background(), report.Envelope{}, history, limit)
	if len(got.Commands) != 1 || got.Commands[0].Command != small.Commands[0].Command ||
		!slices.Contains(got.Warnings, "command_report_size_limit") {
		t.Fatalf("size limit did not preserve a partial report: %+v", got)
	}
	if len(raw(got.Commands)) > limit+1 {
		t.Fatalf("command array exceeded its byte budget")
	}
}

func TestBuildReportsEmptyAndCanceledHistories(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx     context.Context
		history []session.Observation
		warning string
	}{
		{context.Background(), []session.Observation{{ThreadID: "root", CallID: "other", Name: "unrelated"}}, "command_history_unavailable"},
		{ctx, []session.Observation{event("cmd", "root", nil, nil)}, "command_report_incomplete"},
	} {
		got := Build(tc.ctx, report.Envelope{}, session.History{Observations: tc.history})
		if len(got.Commands) != 0 || !slices.Equal(got.Warnings, []string{tc.warning}) {
			t.Fatalf("unexpected result: %+v", got)
		}
	}
}

func TestBuildKeepsMeasurementsForInterruptedCapture(t *testing.T) {
	large := strings.Repeat("x", 9000)
	o := session.Observation{
		ThreadID: "root", CallID: "interrupt", EventKind: "exec_command_end", Model: "gpt-5",
		Payload: json.RawMessage(`{"command":["sh"],"status":"interrupted","aggregated_output":"partial"}`),
		Output: raw(map[string]string{"type": "input_text", "text": frame(
			"Warning: truncated output (original token count: 99999)\nTotal output lines: 1\n\n" + large)}),
	}
	got := Build(context.Background(), report.Envelope{}, session.History{Observations: []session.Observation{o}})
	if len(got.Commands) != 1 {
		t.Fatalf("unexpected commands: %+v", got)
	}
	row := got.Commands[0]
	value(t, row.ModelOutputBytes, int64(len(large)))
	value(t, row.Truncated, true)
	value(t, row.CapturedOutputTokensEstimate, 1)
	if row.Outcome != "interrupted" || row.OutputBytes != nil {
		t.Fatalf("unexpected partial measurements: %+v", got)
	}
}

func TestBuildRejectsMissingCommandAndOversizedPlainText(t *testing.T) {
	missing := event("missing", "root", nil, nil)
	missing.Payload = json.RawMessage(`{"exit_code":0}`)
	o := event("oversized", "root", nil, nil)
	o.Arguments = raw(map[string]string{"cmd": strings.Repeat("x", 1000)})
	got := build(context.Background(), report.Envelope{}, session.History{Observations: []session.Observation{missing, o}}, 256)
	if len(got.Commands) != 0 || !slices.Contains(got.Warnings, "command_text_unavailable") ||
		!slices.Contains(got.Warnings, "command_report_size_limit") {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestBuildUsesStructuredSuccessfulExit(t *testing.T) {
	o := event("exit", "root", nil, nil)
	o.Payload = json.RawMessage(`{"command":["echo"],"exit_code":0,"aggregated_output":""}`)
	got := Build(context.Background(), report.Envelope{}, session.History{Observations: []session.Observation{o}})
	if len(got.Commands) != 1 || got.Commands[0].Outcome != "completed" {
		t.Fatalf("unexpected commands: %+v", got)
	}
	value(t, got.Commands[0].OutputBytes, int64(0))
}

func TestRankLabelsByCountThenName(t *testing.T) {
	rows := []Execution{
		{CommandNames: []string{"z", "ls", "cat"}},
		{CommandNames: []string{"z", "ls"}},
		{CommandNames: []string{"z"}},
		{CommandNames: []string{"a"}},
	}
	want := []rankedLabel{{"z", 3}, {"ls", 2}, {"a", 1}, {"cat", 1}}
	if got := rankLabels(rows, func(row Execution) []string { return row.CommandNames }); !slices.Equal(got, want) {
		t.Fatalf("ranked labels = %v, want %v", got, want)
	}
}
