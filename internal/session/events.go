package session

import (
	"bytes"
	"encoding/json"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Observation is recorded tool or event evidence scoped to one rollout thread.
type Observation struct {
	ThreadID          string
	AgentRole         string
	AgentName         string
	Model             string
	CallID            string
	Kind              string
	EventKind         string
	Name              string
	CWD               string
	Timestamp         *time.Time
	StartedAt         *time.Time
	EndedAt           *time.Time
	TurnID            string
	DurationMS        *int64
	Arguments         json.RawMessage
	Output            json.RawMessage
	Payload           json.RawMessage
	Success           *bool
	ConflictingOutput bool
	CommandConflicts  CommandConflicts
}

// CommandConflicts keeps disputes local to the evidence that disagreed.
type CommandConflicts struct {
	Command, Directory, Outcome, Capture, Execution bool
}

func (c CommandConflicts) Any() bool {
	return c.Command || c.Directory || c.Outcome || c.Capture || c.Execution
}

type threadEvidence struct {
	threadID        string
	cwd             string
	contextTurn     string
	model           string
	role            string
	name            string
	calls           map[string]int
	observations    []Observation
	ownHistoryStart *uint64
	patchPlans      map[string]eventFields
}

type eventFields struct {
	Type      string                     `json:"type"`
	ID        string                     `json:"id"`
	CallID    string                     `json:"call_id"`
	TurnID    string                     `json:"turn_id"`
	Name      string                     `json:"name"`
	Model     string                     `json:"model"`
	CWD       string                     `json:"cwd"`
	Arguments json.RawMessage            `json:"arguments"`
	Input     json.RawMessage            `json:"input"`
	Action    json.RawMessage            `json:"action"`
	Output    json.RawMessage            `json:"output"`
	Changes   map[string]json.RawMessage `json:"changes"`
	Item      json.RawMessage            `json:"item"`
	Status    string                     `json:"status"`
	ExitCode  *int                       `json:"exit_code"`
	Success   *bool                      `json:"success"`
	IsError   *bool                      `json:"is_error"`
	Duration  *struct {
		Seconds     int64 `json:"secs"`
		Nanoseconds int64 `json:"nanos"`
	} `json:"duration"`
}

func (evidence *threadEvidence) accept(line []byte) bool {
	var record rolloutRecord
	if json.Unmarshal(line, &record) != nil {
		return false
	}
	if evidence.ownHistoryStart != nil {
		if record.Ordinal == nil {
			return false
		}
		if *record.Ordinal < *evidence.ownHistoryStart {
			return true
		}
	}
	switch record.Type {
	case "response_item", "event_msg", "turn_context", "token_usage_record", "inter_agent_communication":
	case "session_meta", "compacted", "history_base", "world_state", "inter_agent_communication_metadata":
		return true
	default:
		return false
	}
	var event eventFields
	if json.Unmarshal(record.Payload, &event) != nil {
		return false
	}
	if record.Type == "turn_context" {
		evidence.cwd = RecordedDirectory(event.CWD)
		evidence.model = event.Model
		if event.TurnID != "" {
			evidence.contextTurn = event.TurnID
			evidence.observations = append(evidence.observations, Observation{
				ThreadID: evidence.threadID, AgentRole: evidence.role, AgentName: evidence.name,
				TurnID: event.TurnID, Kind: "turn_context",
			})
		}
		return true
	}
	turn := evidence.contextTurn
	if event.TurnID != "" {
		turn = event.TurnID
	}
	if record.Type == "event_msg" {
		switch event.Type {
		case "task_started", "turn_started":
			if event.TurnID == "" || evidence.contextTurn != event.TurnID {
				evidence.cwd = RecordedDirectory(event.CWD)
				evidence.model = event.Model
				evidence.contextTurn = event.TurnID
			}
		case "task_complete", "turn_complete", "turn_aborted":
			if event.TurnID == "" || evidence.contextTurn == event.TurnID {
				evidence.cwd, evidence.contextTurn, evidence.model = "", "", ""
			}
		}
	}
	cwd, model := evidence.cwd, evidence.model
	if event.TurnID != "" && evidence.contextTurn != "" && event.TurnID != evidence.contextTurn {
		cwd, model = "", ""
	}
	observation := Observation{ThreadID: evidence.threadID, AgentRole: evidence.role, AgentName: evidence.name, CWD: cwd, Model: model, TurnID: turn}
	if parsed, err := time.Parse(time.RFC3339Nano, record.Timestamp); err == nil {
		parsed = parsed.UTC()
		observation.Timestamp = &parsed
	}
	switch record.Type {
	case "inter_agent_communication":
		var message struct {
			Author    string `json:"author"`
			Recipient string `json:"recipient"`
		}
		if json.Unmarshal(record.Payload, &message) != nil || message.Author == "" || message.Recipient == "" {
			return false
		}
		observation.Kind = "subagent_message"
		evidence.observations = append(evidence.observations, observation)
		return true
	case "token_usage_record":
		observation.Kind, observation.Payload = record.Type, record.Payload
		evidence.observations = append(evidence.observations, observation)
		return true
	case "response_item":
		return evidence.response(observation, event)
	default:
		return evidence.event(observation, event, record.Payload)
	}
}

func (evidence *threadEvidence) response(observation Observation, event eventFields) bool {
	if event.CallID == "" && event.Type == "local_shell_call" {
		event.CallID = event.ID
	}
	switch event.Type {
	case "function_call", "custom_tool_call", "local_shell_call":
		if event.CallID == "" {
			return false
		}
		observation.CallID = event.CallID
		observation.Kind = event.Type
		observation.Name = event.Name
		observation.Arguments = decodeArguments(event.Arguments)
		if event.Type == "custom_tool_call" {
			observation.Arguments = event.Input
		}
		if event.Type == "local_shell_call" {
			observation.Name = "local_shell"
			observation.Arguments = event.Action
		}
		var args struct {
			Workdir          string `json:"workdir"`
			CWD              string `json:"cwd"`
			WorkingDirectory string `json:"working_directory"`
		}
		if json.Unmarshal(observation.Arguments, &args) == nil {
			for _, dir := range []string{args.Workdir, args.CWD, args.WorkingDirectory} {
				if dir != "" {
					observation.CWD = RecordedDirectory(dir)
					break
				}
			}
		}
		current := evidence.operation(observation)
		// The response item provides call syntax, while a paired event supplies
		// the execution's resolved working directory and terminal outcome.
		current.Kind, current.Name, current.Arguments = observation.Kind, observation.Name, observation.Arguments
		current.StartedAt = observation.Timestamp
		current.Model = observation.Model
		current.TurnID = observation.TurnID
		if current.EventKind == "" {
			current.CWD = observation.CWD
		}
		return true
	case "function_call_output", "custom_tool_call_output":
		if event.CallID == "" || len(event.Output) == 0 {
			return false
		}
		observation.CallID = event.CallID
		current := evidence.operation(observation)
		if current.Kind == "" && current.EventKind == "" {
			current.Model = ""
		}
		if len(current.Output) == 0 {
			current.Output = event.Output
		} else if !sameJSON(current.Output, event.Output) {
			current.ConflictingOutput = true
		}
		if current.EndedAt == nil {
			current.EndedAt = observation.Timestamp
		}
		if current.Success == nil && current.EventKind == "" {
			current.Success = event.Success
			if current.Success == nil && event.IsError != nil {
				success := !*event.IsError
				current.Success = &success
			}
		}
		return true
	default:
		return event.Type != ""
	}
}

func (evidence *threadEvidence) event(observation Observation, event eventFields, payload json.RawMessage) bool {
	switch event.Type {
	case "item_completed":
		var item eventFields
		if json.Unmarshal(event.Item, &item) != nil || item.Type == "" {
			return false
		}
		switch item.Type {
		case "CommandExecution":
			item.Type = "exec_command_end"
		case "CollabAgentToolCall":
			var action struct {
				Tool        string                     `json:"tool"`
				ReceiverIDs []string                   `json:"receiver_thread_ids"`
				Statuses    map[string]json.RawMessage `json:"agents_states"`
			}
			if json.Unmarshal(event.Item, &action) != nil {
				return false
			}
			if item.Status != "completed" {
				return true
			}
			switch action.Tool {
			case "spawn_agent", "send_input", "send_message", "followup_task":
				if len(action.ReceiverIDs) != 0 {
					observation.Kind = "delegation"
				}
			case "wait":
				for _, id := range action.ReceiverIDs {
					if completedSubagent(action.Statuses[id]) {
						observation.Kind = "subagent_result"
						break
					}
				}
			}
			if observation.Kind != "" {
				evidence.observations = append(evidence.observations, observation)
			}
			return true
		case "FileChange":
			item.Type = "patch_apply_end"
			// Current FileChange items encode success in their terminal status.
			if item.Success == nil && item.Status == "completed" {
				success := true
				item.Success = &success
			}
		default:
			return true
		}
		item.CallID = item.ID
		return evidence.event(observation, item, event.Item)
	case "patch_apply_begin":
		if event.CallID == "" {
			return false
		}
		evidence.patchPlans[event.CallID] = event
		return true
	case "exec_command_end", "patch_apply_end":
		if event.CallID == "" {
			return false
		}
		observation.CallID, observation.Kind = event.CallID, event.Type
		current := evidence.operation(observation)
		if event.Type == "exec_command_end" && current.EventKind == event.Type {
			current.Payload = mergeCommandCompletion(current.Payload, payload, &current.CommandConflicts)
			if current.CommandConflicts.Outcome {
				current.Success = nil
			} else if current.Success == nil {
				current.Success = eventOutcome(event)
			}
			return true
		}
		current.EventKind = event.Type
		current.Payload = payload
		if observation.Timestamp != nil {
			current.EndedAt = observation.Timestamp
		}
		if event.Duration != nil {
			seconds, nanos := event.Duration.Seconds, event.Duration.Nanoseconds
			if seconds >= 0 && seconds < (1<<63-1)/1000 && nanos >= 0 && nanos < 1e9 {
				ms := seconds*1000 + nanos/1e6
				current.DurationMS = &ms
			}
		}
		if event.Type == "patch_apply_end" {
			plan := evidence.patchPlans[event.CallID]
			if success := eventOutcome(event); success != nil && *success && len(event.Changes) == 0 && len(plan.Changes) > 0 {
				current.Payload, _ = json.Marshal(struct {
					Changes map[string]json.RawMessage `json:"changes"`
				}{Changes: plan.Changes})
			}
			delete(evidence.patchPlans, event.CallID)
		}
		if event.CWD != "" {
			current.CWD = RecordedDirectory(event.CWD)
		}
		current.Success = eventOutcome(event)
		return true
	case "collab_agent_spawn_end", "collab_waiting_end":
		observation.Kind = legacyCollaborationKind(event.Type, payload)
		if observation.Kind != "" {
			evidence.observations = append(evidence.observations, observation)
		}
		return true
	case "token_count", "task_started", "task_complete", "turn_started", "turn_complete", "turn_aborted":
		observation.Kind, observation.Payload = event.Type, payload
		evidence.observations = append(evidence.observations, observation)
		return true
	default:
		return event.Type != ""
	}
}

func sameJSON(left, right json.RawMessage) bool {
	if bytes.Equal(left, right) {
		return true
	}
	var a, b any
	return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && reflect.DeepEqual(a, b)
}

func mergeCommandCompletion(first, later json.RawMessage, conflicts *CommandConflicts) json.RawMessage {
	var original, next map[string]json.RawMessage
	if json.Unmarshal(first, &original) != nil || json.Unmarshal(later, &next) != nil {
		conflicts.Capture = true
		return first
	}
	// Raw events and typed items use different type and identity fields.
	evidence := []string{"command", "cwd", "status", "exit_code", "aggregated_output", "source", "interaction_input", "parsed_cmd", "duration"}
	comparable := []string{"command", "cwd", "status", "exit_code", "aggregated_output", "source", "interaction_input"}
	for _, field := range evidence {
		left, right := original[field], next[field]
		if len(right) == 0 || bytes.Equal(right, []byte("null")) {
			continue
		}
		if len(left) == 0 || bytes.Equal(left, []byte("null")) {
			original[field] = right
		} else if slices.Contains(comparable, field) && !sameJSON(left, right) {
			switch field {
			case "command":
				conflicts.Command = true
			case "cwd":
				conflicts.Directory = true
			case "status":
				conflicts.Outcome, conflicts.Capture = true, true
				if string(left) == `"declined"` || string(right) == `"declined"` {
					conflicts.Execution = true
				}
			case "exit_code":
				conflicts.Outcome = true
				var before, after int
				if json.Unmarshal(left, &before) != nil || json.Unmarshal(right, &after) != nil || before < 0 || after < 0 {
					conflicts.Capture = true
				}
			case "aggregated_output":
				conflicts.Capture = true
			default:
				conflicts.Execution = true
			}
		}
	}
	combined, err := json.Marshal(original)
	if err != nil {
		conflicts.Capture = true
		return first
	}
	return combined
}

func legacyCollaborationKind(event string, payload json.RawMessage) string {
	var action struct {
		NewThreadID string                     `json:"new_thread_id"`
		Statuses    map[string]json.RawMessage `json:"statuses"`
	}
	if json.Unmarshal(payload, &action) != nil {
		return ""
	}
	if event == "collab_agent_spawn_end" && action.NewThreadID != "" {
		return "delegation"
	}
	for _, raw := range action.Statuses {
		if completedSubagent(raw) {
			return "subagent_result"
		}
	}
	return ""
}

func completedSubagent(raw json.RawMessage) bool {
	var status map[string]json.RawMessage
	return json.Unmarshal(raw, &status) == nil && status["completed"] != nil
}

func (evidence *threadEvidence) operation(observation Observation) *Observation {
	index, exists := evidence.calls[observation.CallID]
	if !exists {
		index = len(evidence.observations)
		evidence.calls[observation.CallID] = index
		evidence.observations = append(evidence.observations, observation)
	}
	return &evidence.observations[index]
}

func (evidence *threadEvidence) incomplete() bool {
	if len(evidence.patchPlans) > 0 {
		return true
	}
	for _, operation := range evidence.observations {
		switch operation.Kind {
		case "":
			return true
		case "function_call", "custom_tool_call", "local_shell_call":
			if operation.EventKind == "" && len(operation.Output) == 0 {
				return true
			}
		}
	}
	return false
}

func decodeArguments(value json.RawMessage) json.RawMessage {
	var encoded string
	if json.Unmarshal(value, &encoded) == nil && json.Valid([]byte(encoded)) {
		return json.RawMessage(encoded)
	}
	return value
}

func eventOutcome(event eventFields) *bool {
	if event.Status == "failed" || event.Status == "declined" || event.Status == "interrupted" {
		success := false
		return &success
	}
	if event.Success != nil {
		return event.Success
	}
	if event.Type == "exec_command_end" && event.ExitCode != nil {
		success := *event.ExitCode == 0
		return &success
	}
	return nil
}

// RecordedDirectory decodes absolute local paths and local file URIs.
func RecordedDirectory(path string) string {
	if strings.ContainsRune(path, 0) {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	uri, err := url.Parse(path)
	if err != nil || uri.Scheme != "file" || (uri.Host != "" && uri.Host != "localhost") ||
		uri.User != nil || uri.RawQuery != "" || uri.ForceQuery || uri.Fragment != "" ||
		!filepath.IsAbs(uri.Path) || strings.ContainsRune(uri.Path, 0) {
		return ""
	}
	return uri.Path
}
