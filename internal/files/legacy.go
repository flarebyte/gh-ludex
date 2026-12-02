package files

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/flarebyte/gh-ludex/internal/session"
)

var (
	execResult     = regexp.MustCompile(`^(Chunk ID: [^\r\n]+\n)?Wall time: [0-9]+(\.[0-9]+)? seconds\nProcess exited with code 0\r?\n`)
	literalCommand = regexp.MustCompile(`^[a-zA-Z0-9_.+@%/ \t-]+$`)
)

func classifyLegacyCommand(observation session.Observation) evidence {
	found := evidence{cwd: observation.CWD, unresolved: unresolvedShell, incomplete: true}
	if isFailure(observation.Success) {
		return found
	}
	var output string
	if json.Unmarshal(observation.Output, &output) != nil || !execResult.MatchString(output) {
		return found
	}
	var arguments struct {
		Cmd              string          `json:"cmd"`
		Command          json.RawMessage `json:"command"`
		Workdir          string          `json:"workdir"`
		WorkingDirectory string          `json:"working_directory"`
	}
	if json.Unmarshal(observation.Arguments, &arguments) != nil {
		return found
	}
	if arguments.Workdir != "" {
		found.cwd = arguments.Workdir
	} else if arguments.WorkingDirectory != "" {
		found.cwd = arguments.WorkingDirectory
	}
	command := arguments.Cmd
	var argv []string
	if command == "" && json.Unmarshal(arguments.Command, &command) != nil {
		if json.Unmarshal(arguments.Command, &argv) != nil {
			return found
		}
	}
	if len(argv) == 0 {
		if !literalCommand.MatchString(command) {
			return found
		}
		argv = strings.Fields(command)
	}
	found.reads = literalReadOperands(argv)
	found.incomplete = len(found.reads) == 0
	return found
}

// literalReadOperands recognizes only direct reads whose arguments are unambiguous.
func literalReadOperands(argv []string) []string {
	if len(argv) < 2 {
		return nil
	}
	operands := argv[1:]
	switch argv[0] {
	case "cat":
	case "head", "tail":
		if len(operands) >= 2 && operands[0] == "-n" {
			if lines, err := strconv.Atoi(operands[1]); err != nil || lines <= 0 {
				return nil
			}
			operands = operands[2:]
		}
	default:
		return nil
	}
	explicitOperands := len(operands) != 0 && operands[0] == "--"
	if explicitOperands {
		operands = operands[1:]
	}
	for _, path := range operands {
		if path == "" || path == "-" || (!explicitOperands && strings.HasPrefix(path, "-")) {
			return nil
		}
	}
	return operands
}
