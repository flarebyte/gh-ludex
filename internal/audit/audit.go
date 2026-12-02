package audit

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/flarebyte/gh-ludex/internal/project"
	"github.com/flarebyte/gh-ludex/internal/session"
)

type codexCheck struct {
	Status  string  `json:"status"`
	Version *string `json:"version"`
	Reason  *string `json:"reason"`
}

type sessionCheck struct {
	Status        string  `json:"status"`
	MatchingCount *int    `json:"matchingSessionCount"`
	ReadableCount *int    `json:"readableSessionCount"`
	Reason        *string `json:"reason"`
}

type warning struct {
	Code string `json:"code"`
}

type report struct {
	SchemaVersion   int          `json:"schemaVersion"`
	Codex           codexCheck   `json:"codex"`
	ProjectSessions sessionCheck `json:"projectSessions"`
	Warnings        []warning    `json:"warnings"`
}

func Run(output io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result := inspect(ctx)
	if err := json.NewEncoder(output).Encode(result); err != nil || result.ProjectSessions.Status != "ready" {
		return 1
	}
	return 0
}

func inspect(ctx context.Context) report {
	codexUnavailable := "codex_unavailable"
	historyUnavailable := "history_unavailable"
	result := report{
		SchemaVersion:   1,
		Codex:           codexCheck{Status: "unavailable"},
		ProjectSessions: sessionCheck{Status: "unknown", Reason: &codexUnavailable},
		Warnings:        []warning{},
	}
	binary, err := exec.LookPath("codex")
	if err != nil {
		reason := "codex_not_found"
		result.Codex.Reason = &reason
		return result
	}
	version, err := session.Version(ctx, binary)
	if err != nil {
		reason := "codex_version_failed"
		result.Codex.Reason = &reason
		return result
	}
	result.Codex = codexCheck{Status: "ready", Version: &version}
	result.ProjectSessions.Reason = &historyUnavailable
	cwd, err := os.Getwd()
	if err != nil {
		return result
	}
	_, matches, err := project.Scope(ctx, cwd)
	if err != nil {
		return result
	}
	server, err := session.Start(ctx, binary, false)
	if err != nil {
		return result
	}
	defer server.Close()
	window, indeterminate, err := session.Window(ctx, server.List, matches)
	if indeterminate {
		result.Warnings = append(result.Warnings, warning{Code: "session_scope_indeterminate"})
	}
	if err != nil {
		return result
	}
	matching := len(window)
	if matching == 0 && indeterminate {
		reason := "session_scope_indeterminate"
		result.ProjectSessions.Reason = &reason
		return result
	}
	readable := 0
	result.ProjectSessions.MatchingCount = &matching
	if matching == 0 {
		reason := "no_matching_sessions"
		result.ProjectSessions = sessionCheck{Status: "unavailable", MatchingCount: &matching, ReadableCount: &readable, Reason: &reason}
		return result
	}
	home, err := session.HistoryRoot()
	if err != nil {
		return result
	}
	for _, thread := range window {
		if ctx.Err() != nil {
			return result
		}
		if session.Readable(home, thread) {
			readable++
		}
	}
	if readable != matching {
		result.Warnings = append(result.Warnings, warning{Code: "session_unreadable"})
	}
	result.ProjectSessions.ReadableCount = &readable
	if readable > 0 {
		result.ProjectSessions.Status = "ready"
		result.ProjectSessions.Reason = nil
	} else {
		reason := "no_readable_sessions"
		result.ProjectSessions.Status = "unavailable"
		result.ProjectSessions.Reason = &reason
	}
	return result
}
