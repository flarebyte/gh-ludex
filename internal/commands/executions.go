package commands

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/session"
)

type Execution struct {
	ThreadID                  string   `json:"threadId"`
	AgentRole                 *string  `json:"agentRole"`
	Command                   string   `json:"command"`
	CWD                       string   `json:"cwd,omitempty"`
	Outcome                   string   `json:"outcome,omitempty"`
	OutputBytes               *int64   `json:"outputBytes"`
	ModelOutputBytes          *int64   `json:"modelOutputBytes"`
	ModelOutputTokensEstimate *int     `json:"modelOutputTokensEstimate"`
	Tokenizer                 *string  `json:"tokenizer"`
	Truncated                 *bool    `json:"truncated"`
	RetainedPercent           *float64 `json:"retainedPercent"`
}

type Report struct {
	report.Envelope
	Commands []Execution `json:"commands"`
}

type commandEvent struct {
	Command          []string `json:"command"`
	CWD              string   `json:"cwd"`
	Status           string   `json:"status"`
	ExitCode         *int     `json:"exit_code"`
	AggregatedOutput *string  `json:"aggregated_output"`
	Source           string   `json:"source"`
	InteractionInput *string  `json:"interaction_input"`
}

func Build(ctx context.Context, envelope report.Envelope, history session.History) Report {
	result := Report{Envelope: envelope, Commands: []Execution{}}
	if result.Warnings == nil {
		result.Warnings = []string{}
	}
	type orderedExecution struct {
		row Execution
		at  *time.Time
	}
	var rows []orderedExecution
	type executionID struct{ thread, call string }
	seen := make(map[executionID]bool)
	for _, observation := range history.Observations {
		if ctx.Err() != nil {
			result.warn("command_report_incomplete")
			break
		}
		id := executionID{observation.ThreadID, observation.CallID}
		if id.thread == "" || id.call == "" || seen[id] {
			continue
		}
		row, ok := result.execution(observation)
		if !ok {
			continue
		}
		seen[id] = true
		at := observation.StartedAt
		if at == nil {
			at = observation.Timestamp
		}
		rows = append(rows, orderedExecution{row, at})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i].at, rows[j].at
		return left != nil && (right == nil || left.Before(*right))
	})
	for _, item := range rows {
		result.Commands = append(result.Commands, item.row)
	}
	if len(result.Commands) == 0 && len(result.Warnings) == 0 {
		result.warn("command_history_unavailable")
	}
	return result
}

func (r *Report) warn(code string) {
	if !slices.Contains(r.Warnings, code) {
		r.Warnings = append(r.Warnings, code)
	}
}

func (r *Report) execution(observation session.Observation) (Execution, bool) {
	knownTool := shellTool(observation.Name)
	var event commandEvent
	hasEvent := observation.EventKind == "exec_command_end" &&
		json.Unmarshal(observation.Payload, &event) == nil
	conflicts := observation.CommandConflicts
	if conflicts.Any() || observation.ConflictingOutput {
		r.warn("command_record_conflict")
	}
	if conflicts.Execution || observation.Name == "write_stdin" || event.Source == "unified_exec_interaction" || event.InteractionInput != nil || event.Status == "declined" {
		return Execution{}, false
	}
	if !knownTool && !hasEvent {
		return Execution{}, false
	}
	var retained modelOutput
	if !observation.ConflictingOutput {
		retained = readModelOutput(observation.Output)
	}
	if !hasEvent && (!knownTool || !retained.launched) {
		return Execution{}, false
	}
	command := recordedCommand(observation.Arguments)
	if command == "" && !conflicts.Command {
		command = quoteCommand(event.Command)
	}
	if command == "" {
		r.warn("command_text_unavailable")
		return Execution{}, false
	}
	row := Execution{ThreadID: observation.ThreadID, Command: command}
	if !conflicts.Directory {
		row.CWD = session.RecordedDirectory(event.CWD)
		if event.CWD == "" {
			row.CWD = session.RecordedDirectory(observation.CWD)
		}
	}
	if !conflicts.Outcome {
		row.Outcome = observedOutcome(event, retained.outcome)
	}
	if observation.AgentRole != "" {
		row.AgentRole = &observation.AgentRole
	}
	if hasEvent && !conflicts.Capture && event.hasCompletedCapture() {
		row.OutputBytes = completeOutputBytes(event.AggregatedOutput)
	}
	r.measure(&row, retained, event.AggregatedOutput, observation.Model)
	return row, true
}

func (event commandEvent) hasCompletedCapture() bool {
	if event.Status == "interrupted" || event.Status == "in_progress" {
		return false
	}
	if event.ExitCode != nil {
		// A negative sentinel can be a launch/capture diagnostic, rather than process output.
		return *event.ExitCode >= 0
	}
	return event.Status == "completed"
}

func shellTool(name string) bool {
	switch name {
	case "exec_command", "shell_command", "shell", "local_shell", "run_command":
		return true
	default:
		return false
	}
}

func observedOutcome(event commandEvent, framed string) string {
	switch event.Status {
	case "declined", "interrupted":
		return event.Status
	}
	if event.ExitCode != nil {
		if *event.ExitCode == 0 {
			return "completed"
		}
		return "failed"
	}
	switch event.Status {
	case "completed", "failed", "in_progress":
		return event.Status
	}
	return framed
}

func recordedCommand(raw json.RawMessage) string {
	var fields struct {
		Cmd     string          `json:"cmd"`
		Command json.RawMessage `json:"command"`
	}
	if json.Unmarshal(raw, &fields) != nil {
		return ""
	}
	if fields.Cmd != "" {
		return fields.Cmd
	}
	var command string
	if json.Unmarshal(fields.Command, &command) == nil && command != "" {
		return command
	}
	var argv []string
	if json.Unmarshal(fields.Command, &argv) == nil {
		return quoteCommand(argv)
	}
	return ""
}

// quoteCommand preserves the argument boundaries of recorded argv.
func quoteCommand(argv []string) string {
	escaped := make([]string, len(argv))
	for i, term := range argv {
		if term == "" || strings.ContainsFunc(term, func(r rune) bool {
			return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
				strings.ContainsRune("-_./:@%+,=", r))
		}) {
			term = "'" + strings.ReplaceAll(term, "'", "'\"'\"'") + "'"
		}
		escaped[i] = term
	}
	return strings.Join(escaped, " ")
}
