package tokens

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/flarebyte/gh-ludex/internal/session"
)

type Row struct {
	Request               bool    `json:"-"`
	ThreadID              string  `json:"threadId"`
	Agent                 string  `json:"agent"`
	AgentRole             *string `json:"agentRole"`
	Turn                  *int    `json:"turn"`
	Timestamp             *string `json:"timestamp"`
	DurationMS            *int64  `json:"durationMs"`
	Type                  string  `json:"type"`
	Description           string  `json:"description"`
	InputTokens           *int64  `json:"inputTokens"`
	CachedInputTokens     *int64  `json:"cachedInputTokens"`
	OutputTokens          *int64  `json:"outputTokens"`
	ReasoningOutputTokens *int64  `json:"reasoningOutputTokens"`
}

type Turn struct {
	ThreadID                        string
	Agent                           string
	AgentRole                       *string
	Number                          int
	StartsAt                        *time.Time
	InputUncertain, OutputUncertain bool
}

type timeline struct {
	rows     []Row
	turns    []Turn
	warnings []string
}

type timedRow struct {
	Row
	at *time.Time
}

type localTurn struct {
	Turn
	reported  bool
	lastUsage *time.Time
}

type timelineEvent struct {
	session.Observation
	turn *localTurn
}

type pendingActivity struct {
	row   timedRow
	start *time.Time
	turn  *localTurn
}

func buildTimeline(rootID string, observations []session.Observation) timeline {
	result := timeline{rows: []Row{}}
	threads := make(map[string][]session.Observation)
	var order []string
	for _, observation := range observations {
		if _, exists := threads[observation.ThreadID]; !exists {
			order = append(order, observation.ThreadID)
		}
		threads[observation.ThreadID] = append(threads[observation.ThreadID], observation)
	}
	var rows, totals []timedRow
	warnings := make(map[string]bool)
	roles := make(map[string]*string)
	for _, id := range order {
		meta := threads[id][0]
		if role := meta.AgentRole; role != "" {
			roles[id] = &role
		}
		agent := "subagent"
		if id == rootID {
			agent = "main"
		} else if name := meta.AgentName; name != "" {
			agent = name
		} else if role := meta.AgentRole; role != "" {
			agent = role
		}
		threadRows, threadTotal, turns, threadWarnings := threadTimeline(id, agent, threads[id])
		rows = append(rows, threadRows...)
		for i := range turns {
			turns[i].AgentRole = roles[id]
		}
		result.turns = append(result.turns, turns...)
		if threadTotal != nil {
			totals = append(totals, *threadTotal)
		}
		for _, warning := range threadWarnings {
			if !warnings[warning] {
				warnings[warning] = true
				result.warnings = append(result.warnings, warning)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i].at, rows[j].at
		return left != nil && (right == nil || left.Before(*right))
	})
	sort.Slice(totals, func(i, j int) bool { return totals[i].ThreadID < totals[j].ThreadID })
	for _, row := range append(rows, totals...) {
		row.AgentRole = roles[row.ThreadID]
		result.rows = append(result.rows, row.Row)
	}
	return result
}

func threadTimeline(id, agent string, observations []session.Observation) ([]timedRow, *timedRow, []Turn, []string) {
	events, turns := threadTurns(id, agent, observations)
	samples := make([]usageSample, len(events))
	haveActivity := false
	newActivity := false
	for i, event := range events {
		switch event.Kind {
		case "token_usage_record", "token_count":
			samples[i] = usageSample{Kind: event.Kind, Payload: event.Payload, ThreadID: id,
				Attributable: event.turn != nil || haveActivity, NewActivity: newActivity}
			if event.Kind == "token_usage_record" || hasUsageInfo(event.Payload) {
				newActivity = false
			}
		case "turn_context":
			// Context identifies a turn without proving a model request.
		case "task_started", "turn_started":
			haveActivity, newActivity = false, true
		case "task_complete", "turn_complete", "turn_aborted":
			haveActivity, newActivity = false, false
		default:
			haveActivity, newActivity = true, true
		}
	}
	accounted := accountUsage(samples)
	for _, gap := range accounted.Gaps {
		if turn := events[gap.Index].turn; turn != nil {
			record := &turns[turn.Number-1]
			record.InputUncertain = record.InputUncertain || gap.Input
			record.OutputUncertain = record.OutputUncertain || gap.Output
		}
	}
	requests := make(map[int]tokenCounts, len(accounted.Requests))
	for _, request := range accounted.Requests {
		requests[request.Index] = request.Counts
	}
	var rows []timedRow
	var pending []pendingActivity
	for i, event := range events {
		switch event.Kind {
		case "task_started", "turn_started", "task_complete", "turn_complete", "turn_aborted":
			rows = flushActivities(rows, pending)
			pending = pending[:0]
		case "token_usage_record", "token_count":
			counts, known := requests[i]
			if !known {
				continue
			}
			var group []pendingActivity
			for _, activity := range pending {
				if activity.turn == event.turn && associated(activity, event.Timestamp, event.turn) {
					group = append(group, activity)
				} else {
					rows = append(rows, activity.row)
				}
			}
			pending = pending[:0]
			rows = append(rows, requestRow(id, agent, event, counts, group))
			if event.turn != nil {
				event.turn.reported = true
				event.turn.lastUsage = event.Timestamp
			}
		default:
			row, keep := activityRow(id, agent, event)
			if !keep {
				continue
			}
			if row.Type == "delegation" || row.Type == "subagent_result" || row.Type == "subagent_message" || row.Type == "unknown_command" {
				rows = flushActivities(rows, pending)
				pending = pending[:0]
				rows = append(rows, row)
				continue
			}
			pending = append(pending, pendingActivity{row: row, start: event.StartedAt, turn: event.turn})
		}
	}
	rows = flushActivities(rows, pending)
	var total *timedRow
	if accounted.Total != nil {
		row := newRow(id, agent, nil, nil, "session_total", "Recorded thread total")
		row.applyCounts(*accounted.Total)
		total = &row
	}
	return rows, total, turns, accounted.Warnings
}

func hasUsageInfo(payload json.RawMessage) bool {
	var event struct {
		Info *struct{} `json:"info"`
	}
	return json.Unmarshal(payload, &event) == nil && event.Info != nil
}

func flushActivities(rows []timedRow, pending []pendingActivity) []timedRow {
	for _, item := range pending {
		rows = append(rows, item.row)
	}
	return rows
}

func threadTurns(id, agent string, observations []session.Observation) ([]timelineEvent, []Turn) {
	byID := make(map[string]*localTurn)
	var turns []*localTurn
	var active *localTurn
	var events []timelineEvent
	for _, observation := range observations {
		turn := active
		start := observation.Kind == "task_started" || observation.Kind == "turn_started"
		if observation.TurnID != "" {
			turn = byID[observation.TurnID]
		}
		if (turn == nil && (start || observation.TurnID != "")) || (start && observation.TurnID == "") {
			turn = &localTurn{Turn: Turn{ThreadID: id, Agent: agent, Number: len(turns) + 1}}
			turns = append(turns, turn)
			if observation.TurnID != "" {
				byID[observation.TurnID] = turn
			}
		}
		if start {
			active = turn
			if turn.StartsAt == nil {
				turn.StartsAt = observation.Timestamp
			}
		}
		events = append(events, timelineEvent{Observation: observation, turn: turn})
		switch observation.Kind {
		case "task_complete", "turn_complete", "turn_aborted":
			if active == turn {
				active = nil
			}
		}
	}
	result := make([]Turn, len(turns))
	for i, turn := range turns {
		result[i] = turn.Turn
	}
	return events, result
}

func associated(activity pendingActivity, usageTime *time.Time, turn *localTurn) bool {
	if activity.row.at != nil && usageTime != nil && activity.row.at.After(*usageTime) {
		return false
	}
	return activity.start == nil || turn == nil || turn.lastUsage == nil || activity.start.After(*turn.lastUsage)
}
