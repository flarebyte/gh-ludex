package tokens

import (
	"context"

	"github.com/flarebyte/gh-ludex/internal/project"
	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/session"
)

type Report struct {
	report.Envelope
	CurrentCodebaseSizeBytes *int64 `json:"currentCodebaseSizeBytes"`
	Rows                     []Row  `json:"rows"`
	Turns                    []Turn `json:"-"`
}

func Build(ctx context.Context, envelope report.Envelope, history session.History) Report {
	timeline := buildTimeline(envelope.Session.ID, history.Observations)
	envelope.Warnings = append(envelope.Warnings, timeline.warnings...)
	if len(timeline.rows) == 0 && len(envelope.Warnings) == 0 {
		envelope.Warnings = append(envelope.Warnings, "token_history_unavailable")
	}
	return Report{
		Envelope: envelope, CurrentCodebaseSizeBytes: project.TrackedSize(ctx, envelope.Session.ProjectRoot),
		Rows: timeline.rows, Turns: timeline.turns,
	}
}
