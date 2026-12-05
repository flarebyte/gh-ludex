package tokens

import (
	"fmt"
	"strings"
	"time"

	"github.com/flarebyte/gh-ludex/internal/session"
)

func requestRow(id, agent string, event timelineEvent, counts tokenCounts, group []pendingActivity) timedRow {
	kind, description := summarizeGroup(group)
	row := newRow(id, agent, event.turn, event.Timestamp, kind, description)
	var first *time.Time
	if event.turn != nil && !event.turn.reported {
		first = event.turn.StartsAt
	}
	for _, activity := range group {
		if start := activity.start; start != nil && (first == nil || start.Before(*first)) {
			first = start
		}
	}
	row.DurationMS = elapsed(first, event.Timestamp)
	row.Request = true
	row.applyCounts(counts)
	return row
}

func summarizeGroup(group []pendingActivity) (string, string) {
	if len(group) == 0 {
		return "request", "Model request"
	}
	kind := group[0].row.Type
	var descriptions []string
	for i := 0; i < len(group); {
		j := i + 1
		for j < len(group) && group[j].row.Type == group[i].row.Type {
			j++
		}
		if group[i].row.Type != kind {
			kind = "request"
		}
		description := group[i].row.Description
		if j-i > 1 {
			description = fmt.Sprintf("%s (%d operations)", description, j-i)
		}
		descriptions = append(descriptions, description)
		i = j
	}
	return kind, strings.Join(descriptions, ", ")
}

func activityRow(id, agent string, event timelineEvent) (timedRow, bool) {
	kind, description := classifyActivity(event.Observation)
	if kind == "" {
		return timedRow{}, false
	}
	at := event.EndedAt
	if at == nil {
		at = event.Timestamp
	}
	row := newRow(id, agent, event.turn, at, kind, description)
	row.DurationMS = event.DurationMS
	if row.DurationMS == nil {
		row.DurationMS = elapsed(event.StartedAt, event.EndedAt)
	}
	return row, true
}

func classifyActivity(event session.Observation) (string, string) {
	switch event.Kind {
	case "delegation":
		return "delegation", "Delegated work to a subagent"
	case "subagent_result":
		return "subagent_result", "Received a subagent result"
	case "subagent_message":
		return "subagent_message", "Recorded a subagent message"
	}
	if event.EventKind == "patch_apply_end" || event.Name == "apply_patch" {
		if event.Success != nil && *event.Success {
			return "edit", "Edited files"
		}
		return "edit", "Attempted a file edit"
	}
	if event.EventKind == "exec_command_end" || session.ShellTool(event.Name) {
		command, ok := event.CommandCompletion()
		if ok && len(command.Actions) != 0 {
			readOnly := true
			for _, action := range command.Actions {
				readOnly = readOnly && action.Type == "read"
			}
			if readOnly && event.Success != nil && *event.Success {
				return "read", "Read files"
			}
			if !readOnly {
				return "command", "Ran a command"
			}
		}
		return "unknown_command", "Observed a command with unresolved activity"
	}
	if event.CallID != "" {
		return "tool", "Observed a tool call or result"
	}
	return "", ""
}

func newRow(id, agent string, turn *localTurn, at *time.Time, kind, description string) timedRow {
	row := timedRow{Row: Row{ThreadID: id, Agent: agent, Type: kind, Description: description}, at: at}
	if turn != nil {
		row.Turn = &turn.Number
	}
	if at != nil {
		stamp := at.UTC().Format(time.RFC3339Nano)
		row.Timestamp = &stamp
	}
	return row
}

func (row *timedRow) applyCounts(counts tokenCounts) {
	row.InputTokens = counts.Input
	row.CachedInputTokens = counts.CachedInput
	row.OutputTokens = counts.Output
	row.ReasoningOutputTokens = counts.ReasoningOutput
}

func elapsed(start, end *time.Time) *int64 {
	if start == nil || end == nil || end.Before(*start) {
		return nil
	}
	duration := end.Sub(*start).Milliseconds()
	return &duration
}
