// Package files summarizes evidenced file activity for a selected session.
package files

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/flarebyte/gh-ludex/internal/session"
)

type Activity struct {
	Path      string `json:"path"`
	ReadCount int    `json:"readCount"`
	EditCount int    `json:"editCount"`
	SizeBytes *int64 `json:"sizeBytes"`
}

type UnresolvedOperation struct {
	Description string `json:"description"`
}

type Result struct {
	Files                []Activity            `json:"files"`
	UnresolvedOperations []UnresolvedOperation `json:"unresolvedOperations"`
	Limitations          []string              `json:"limitations"`
}

const unresolvedShell = "Recorded shell operation has no reliably identifiable file path"
const unresolvedPatch = "Recorded edit could not be attributed to a file"

type evidence struct {
	reads      []string
	edits      []string
	cwd        string
	unresolved string
	incomplete bool
}

type recordedPath struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

type commandEvent struct {
	CWD       string         `json:"cwd"`
	ParsedCmd []recordedPath `json:"parsed_cmd"`
	Status    string         `json:"status"`
	ExitCode  *int           `json:"exit_code"`
}

type patchChange struct {
	Type     string `json:"type"`
	MovePath string `json:"move_path"`
}

type patchEvent struct {
	Status  string                 `json:"status"`
	Success *bool                  `json:"success"`
	Changes map[string]patchChange `json:"changes"`
}

// Aggregate counts each evidenced path once per operation and category.
func Aggregate(projectRoot string, observations []session.Observation) Result {
	result := Result{
		Files:                []Activity{},
		UnresolvedOperations: []UnresolvedOperation{},
		Limitations: []string{
			"Counts cover file activity identifiable in the selected Codex session logs.",
			"File sizes were measured at invocation.",
		},
	}
	byPath := make(map[string]Activity)
	for _, observation := range observations {
		found := classify(observation)
		reads, unresolvedReads := normalizedPaths(found.cwd, found.reads)
		edits, unresolvedEdits := normalizedPaths(found.cwd, found.edits)
		for path := range reads {
			activity := byPath[path]
			activity.ReadCount++
			byPath[path] = activity
		}
		for path := range edits {
			activity := byPath[path]
			activity.EditCount++
			byPath[path] = activity
		}
		if found.unresolved != "" && (found.incomplete || unresolvedReads || unresolvedEdits) {
			result.UnresolvedOperations = append(result.UnresolvedOperations, UnresolvedOperation{
				Description: found.unresolved,
			})
		}
	}
	for path, activity := range byPath {
		activity.Path = displayPath(projectRoot, path)
		activity.SizeBytes = currentSize(path)
		result.Files = append(result.Files, activity)
	}
	sort.Slice(result.Files, func(i, j int) bool { return result.Files[i].Path < result.Files[j].Path })
	sort.Slice(result.UnresolvedOperations, func(i, j int) bool {
		return result.UnresolvedOperations[i].Description < result.UnresolvedOperations[j].Description
	})
	return result
}

func classify(observation session.Observation) evidence {
	switch observation.EventKind {
	case "exec_command_end":
		return classifyCommandEvent(observation)
	case "patch_apply_end":
		return classifyPatchEvent(observation)
	}
	switch observation.Name {
	case "exec_command", "shell", "shell_command", "local_shell":
		return classifyLegacyCommand(observation)
	case "apply_patch":
		return classifyLegacyPatch(observation)
	default:
		return evidence{}
	}
}

func classifyCommandEvent(observation session.Observation) evidence {
	found := evidence{cwd: observation.CWD, unresolved: unresolvedShell, incomplete: true}
	var event commandEvent
	if json.Unmarshal(observation.Payload, &event) != nil {
		return found
	}
	if event.CWD != "" {
		found.cwd = event.CWD
	}
	if isFailure(observation.Success) || (event.ExitCode != nil && *event.ExitCode != 0) ||
		(event.Status != "" && event.Status != "completed") {
		return found
	}
	if event.ExitCode == nil && !isSuccess(observation.Success) {
		return found
	}
	found.incomplete = len(event.ParsedCmd) == 0
	for _, command := range event.ParsedCmd {
		if command.Type == "read" && command.Path != "" {
			found.reads = append(found.reads, command.Path)
		} else {
			found.incomplete = true
		}
	}
	return found
}

func classifyPatchEvent(observation session.Observation) evidence {
	found := evidence{cwd: observation.CWD, unresolved: unresolvedPatch, incomplete: true}
	var event patchEvent
	if json.Unmarshal(observation.Payload, &event) != nil {
		return found
	}
	if isFailure(observation.Success) || isFailure(event.Success) ||
		event.Status == "failed" || event.Status == "declined" {
		return evidence{}
	}
	if event.Status != "" && event.Status != "completed" {
		return found
	}
	if !isSuccess(event.Success) && !isSuccess(observation.Success) {
		return found
	}
	if len(event.Changes) == 0 {
		// Older patch completion events may omit the change list.
		return patchInputEvidence(found, observation.Arguments)
	}
	found.incomplete = false
	for path, change := range event.Changes {
		switch change.Type {
		case "add", "delete", "update":
			found.edits = append(found.edits, path)
			if change.MovePath != "" {
				found.edits = append(found.edits, change.MovePath)
			}
		default:
			found.incomplete = true
		}
	}
	return found
}

func classifyLegacyPatch(observation session.Observation) evidence {
	if isFailure(observation.Success) {
		return evidence{}
	}
	found := evidence{cwd: observation.CWD, unresolved: unresolvedPatch, incomplete: true}
	if !isSuccess(observation.Success) {
		return found
	}
	return patchInputEvidence(found, observation.Arguments)
}

func patchInputEvidence(found evidence, arguments json.RawMessage) evidence {
	var patch string
	if json.Unmarshal(arguments, &patch) != nil {
		return found
	}
	lines := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	if len(lines) < 3 || lines[0] != "*** Begin Patch" || lines[len(lines)-1] != "*** End Patch" {
		return found
	}
	for _, line := range lines[1 : len(lines)-1] {
		for _, prefix := range []string{"*** Add File: ", "*** Delete File: ", "*** Update File: ", "*** Move to: "} {
			if path, ok := strings.CutPrefix(line, prefix); ok {
				found.edits = append(found.edits, path)
				break
			}
		}
	}
	found.incomplete = len(found.edits) == 0
	return found
}

func isSuccess(success *bool) bool { return success != nil && *success }
func isFailure(success *bool) bool { return success != nil && !*success }
