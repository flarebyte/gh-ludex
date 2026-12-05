package session

import (
	"encoding/json"
	"net/url"
	"path/filepath"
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
