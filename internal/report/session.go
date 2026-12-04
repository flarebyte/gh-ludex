package report

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/flarebyte/gh-ludex/internal/project"
	"github.com/flarebyte/gh-ludex/internal/session"
)

const SchemaVersion = 1

type SessionMetadata struct {
	ID          string  `json:"id"`
	CreatedAt   *string `json:"createdAt"`
	UpdatedAt   *string `json:"updatedAt"`
	DurationMS  *int64  `json:"durationMs"`
	ProjectRoot string  `json:"projectRoot"`
	GitCommit   *string `json:"gitCommit"`
}

type Envelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	Session       SessionMetadata `json:"session"`
	Warnings      []string        `json:"warnings"`
}

type DiscoveryError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *DiscoveryError) Write(output io.Writer) int {
	json.NewEncoder(output).Encode(struct {
		SchemaVersion int             `json:"schemaVersion"`
		Error         *DiscoveryError `json:"error"`
	}{SchemaVersion, e})
	return 1
}

// Load selects a root from the audit window and reads its available evidence.
func Load(ctx context.Context, offset int) (Envelope, session.History, *DiscoveryError) {
	failed := &DiscoveryError{"session_discovery_failed", "Could not discover Codex sessions for the current project."}
	lookup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cwd, err := os.Getwd()
	if err != nil {
		return Envelope{}, session.History{}, failed
	}
	root, matches, err := project.Scope(lookup, cwd)
	if err != nil {
		return Envelope{}, session.History{}, failed
	}
	binary, err := exec.LookPath("codex")
	if err != nil {
		return Envelope{}, session.History{}, failed
	}
	server, err := session.Start(lookup, binary, true)
	if err != nil {
		return Envelope{}, session.History{}, failed
	}
	defer server.Close()
	window, indeterminate, err := session.Window(lookup, server.List, matches)
	thread, ok := session.AtOffset(window, offset)
	if err != nil || !ok {
		if err == nil && !indeterminate {
			failed = &DiscoveryError{"session_offset_unavailable", "No indexed project session is available at the requested offset."}
		}
		if sources := server.OtherSources(lookup, matches); len(sources) > 0 {
			failed.Message += " Other indexed Codex session sources found in this checkout: " + strings.Join(sources, ", ") + "."
		}
		return Envelope{}, session.History{}, failed
	}

	envelope := Envelope{SchemaVersion: SchemaVersion, Session: metadata(root, thread), Warnings: []string{}}
	if indeterminate {
		envelope.Warnings = append(envelope.Warnings, "session_scope_indeterminate")
	}
	descendants, err := server.Descendants(lookup, thread.ID)
	if err != nil {
		envelope.Warnings = append(envelope.Warnings, "session_descendants_unavailable")
	}
	home, err := session.HistoryRoot()
	if err != nil {
		envelope.Warnings = append(envelope.Warnings, "session_unreadable")
		return envelope, session.History{}, nil
	}
	history := session.LoadHistory(ctx, home, thread, descendants)
	envelope.Warnings = append(envelope.Warnings, history.Warnings...)
	if envelope.Session.GitCommit == nil {
		envelope.Session.GitCommit = history.GitCommit
	}
	return envelope, history, nil
}

func metadata(projectRoot string, thread session.Thread) SessionMetadata {
	meta := SessionMetadata{
		ID: thread.ID, ProjectRoot: projectRoot,
		CreatedAt: utcTimestamp(thread.CreatedAt), UpdatedAt: utcTimestamp(thread.UpdatedAt),
	}
	if meta.CreatedAt != nil && meta.UpdatedAt != nil && *thread.UpdatedAt >= *thread.CreatedAt {
		duration := (*thread.UpdatedAt - *thread.CreatedAt) * 1000
		meta.DurationMS = &duration
	}
	if thread.GitInfo != nil && thread.GitInfo.SHA != nil && *thread.GitInfo.SHA != "" {
		meta.GitCommit = thread.GitInfo.SHA
	}
	return meta
}

func utcTimestamp(seconds *int64) *string {
	const firstRFC3339Second = -62167219200 // 0000-01-01T00:00:00Z
	const lastRFC3339Second = 253402300799
	if seconds == nil || *seconds < firstRFC3339Second || *seconds > lastRFC3339Second {
		return nil
	}
	timestamp := time.Unix(*seconds, 0).UTC().Format(time.RFC3339)
	return &timestamp
}
