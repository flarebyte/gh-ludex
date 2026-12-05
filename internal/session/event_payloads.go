package session

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
)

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
