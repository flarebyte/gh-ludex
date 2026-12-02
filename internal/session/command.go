package session

import "encoding/json"

// CommandAction is a parsed action recorded by Codex for an execution.
type CommandAction struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

// CommandCompletion holds structured execution evidence. Individual reports
// decide which fields establish the activity or measurements they report.
type CommandCompletion struct {
	Command          []string        `json:"command"`
	CWD              string          `json:"cwd"`
	Status           string          `json:"status"`
	ExitCode         *int            `json:"exit_code"`
	AggregatedOutput *string         `json:"aggregated_output"`
	Source           string          `json:"source"`
	InteractionInput *string         `json:"interaction_input"`
	Actions          []CommandAction `json:"parsed_cmd"`
}

func (o Observation) CommandCompletion() (CommandCompletion, bool) {
	var event CommandCompletion
	if o.EventKind != "exec_command_end" {
		return event, false
	}
	err := json.Unmarshal(o.Payload, &event)
	return event, err == nil
}

// ShellTool identifies tool names that can carry shell execution evidence.
func ShellTool(name string) bool {
	switch name {
	case "exec_command", "shell_command", "shell", "local_shell", "run_command":
		return true
	default:
		return false
	}
}

type CommandArguments struct {
	Text string
	Argv []string
	CWD  string
}

func (o Observation) CommandArguments() CommandArguments {
	var wire struct {
		Cmd              string          `json:"cmd"`
		Command          json.RawMessage `json:"command"`
		Workdir          string          `json:"workdir"`
		WorkingDirectory string          `json:"working_directory"`
	}
	if json.Unmarshal(o.Arguments, &wire) != nil {
		return CommandArguments{}
	}
	args := CommandArguments{Text: wire.Cmd, CWD: wire.Workdir}
	if args.CWD == "" {
		args.CWD = wire.WorkingDirectory
	}
	if args.Text == "" && json.Unmarshal(wire.Command, &args.Text) != nil {
		_ = json.Unmarshal(wire.Command, &args.Argv)
	}
	return args
}
