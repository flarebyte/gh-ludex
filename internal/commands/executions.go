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
	ThreadID                     string   `json:"threadId"`
	AgentRole                    *string  `json:"agentRole"`
	Command                      string   `json:"command"`
	CommandNames                 []string `json:"commandNames"`
	FilePaths                    []string `json:"filePaths"`
	URLs                         []string `json:"urls"`
	CWD                          string   `json:"cwd,omitempty"`
	Outcome                      string   `json:"outcome,omitempty"`
	OutputBytes                  *int64   `json:"outputBytes"`
	ModelOutputBytes             *int64   `json:"modelOutputBytes"`
	CapturedOutputTokensEstimate *int     `json:"capturedOutputTokensEstimate"`
	Truncated                    *bool    `json:"truncated"`
	RetainedPercent              *float64 `json:"retainedPercent"`
}

type Report struct {
	report.Envelope
	Commands []Execution `json:"commands"`
}

// Bound JSON expansion across the command array. Envelope metadata is separate.
const maxCommandRowsBytes = 8 << 20
const unlimitedCommandRows = -1
const commandSchemaVersion = 2

func Build(ctx context.Context, envelope report.Envelope, history session.History) Report {
	return build(ctx, envelope, history, maxCommandRowsBytes)
}

func build(ctx context.Context, envelope report.Envelope, history session.History, budget int) Report {
	envelope.SchemaVersion = commandSchemaVersion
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
		if budget != unlimitedCommandRows {
			// Check large strings before encoding and charge the actual escaped JSON size.
			if len(row.Command)+len(row.ThreadID)+len(row.CWD) > budget {
				result.warn("command_report_size_limit")
				break
			}
			encoded, err := json.Marshal(row)
			if err != nil || len(encoded)+1 > budget {
				result.warn("command_report_size_limit")
				break
			}
			budget -= len(encoded) + 1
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
	knownTool := session.ShellTool(observation.Name)
	event, hasEvent := observation.CommandCompletion()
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
	args := observation.CommandArguments()
	command := args.Text
	var argv []string
	if command == "" {
		argv = args.Argv
		command = quoteCommand(argv)
	}
	if command == "" && !conflicts.Command {
		argv = event.Command
		command = quoteCommand(argv)
	}
	if command == "" {
		r.warn("command_text_unavailable")
		return Execution{}, false
	}
	names, paths, urls := commandSummary(args.Text, argv)
	row := Execution{ThreadID: observation.ThreadID, Command: command, CommandNames: names, FilePaths: paths, URLs: urls}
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
	if hasEvent && !conflicts.Capture {
		if hasCompletedCapture(event) {
			row.OutputBytes = completeOutputBytes(event.AggregatedOutput)
		}
		if event.AggregatedOutput != nil && (event.ExitCode == nil || *event.ExitCode >= 0) {
			estimate := estimateCapturedTokens(*event.AggregatedOutput)
			row.CapturedOutputTokensEstimate = &estimate
		}
	}
	r.measure(&row, retained, event.AggregatedOutput)
	return row, true
}

func hasCompletedCapture(event session.CommandCompletion) bool {
	if event.Status == "interrupted" || event.Status == "in_progress" {
		return false
	}
	if event.ExitCode != nil {
		// A negative sentinel can be a launch/capture diagnostic, rather than process output.
		return *event.ExitCode >= 0
	}
	return event.Status == "completed"
}

func observedOutcome(event session.CommandCompletion, framed string) string {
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
