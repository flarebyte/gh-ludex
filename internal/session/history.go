package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
)

const (
	maxHistoryBytes = 64 << 20
	maxRecordBytes  = 4 << 20
)

// History retains recognized evidence and stable warning codes for one indexed root.
type History struct {
	Observations []Observation
	Warnings     []string
	GitCommit    *string
}

type rolloutRecord struct {
	Ordinal   *uint64         `json:"ordinal"`
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

type rolloutMetadata struct {
	CWD             string  `json:"cwd"`
	Role            string  `json:"agent_role"`
	Nickname        string  `json:"agent_nickname"`
	ParentThreadID  string  `json:"parent_thread_id"`
	OwnHistoryStart *uint64 `json:"subagent_history_start_ordinal"`
	Git             struct {
		Commit *string `json:"commit_hash"`
	} `json:"git"`
}

func metadataPayload(line []byte, id string) json.RawMessage {
	var record struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	var identity struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(line, &record) != nil || record.Type != "session_meta" ||
		json.Unmarshal(record.Payload, &identity) != nil || id == "" || identity.ID != id {
		return nil
	}
	return record.Payload
}

func (history *History) warn(code string) {
	for _, warning := range history.Warnings {
		if warning == code {
			return
		}
	}
	history.Warnings = append(history.Warnings, code)
}

// LoadHistory reads the selected rollout and descendants with verified index links.
func LoadHistory(ctx context.Context, home string, root Thread, descendants []Thread) History {
	history := History{Observations: []Observation{}, Warnings: []string{}}
	budget := int64(maxHistoryBytes)
	if history.loadThread(ctx, home, root, &budget, true) != historyRead {
		return history
	}
	threads, incomplete := descendantThreads(root.ID, descendants)
	if incomplete {
		history.warn("descendant_lineage_incomplete")
	}
	rejected := make(map[string]bool)
	for _, thread := range threads {
		if budget == 0 || ctx.Err() != nil {
			history.warn("history_limit_reached")
			break
		}
		if rejected[thread.ParentThreadID] || history.loadThread(ctx, home, thread, &budget, false) == historyLineageMismatch {
			rejected[thread.ID] = true
		}
	}
	return history
}

type historyStatus uint8

const (
	historyRead historyStatus = iota
	historyUnreadable
	historyLineageMismatch
)

func (history *History) loadThread(ctx context.Context, home string, thread Thread, budget *int64, root bool) historyStatus {
	unreadable := "descendant_history_unreadable"
	if root {
		unreadable = "session_history_unreadable"
	}
	file, err := openRollout(home, thread)
	if err != nil {
		history.warn(unreadable)
		return historyUnreadable
	}
	defer file.Close()
	limited := &io.LimitedReader{R: file, N: *budget}
	defer func() { *budget = limited.N }()
	reader := bufio.NewReader(limited)
	line, err := readRecord(reader)
	metadata := metadataPayload(line, thread.ID)
	if (err != nil && !errors.Is(err, io.EOF)) || metadata == nil {
		history.warn(unreadable)
		return historyUnreadable
	}
	var meta rolloutMetadata
	if json.Unmarshal(metadata, &meta) != nil {
		history.warn("history_record_skipped")
	}
	if root {
		history.GitCommit = meta.Git.Commit
	} else if meta.ParentThreadID != "" && meta.ParentThreadID != thread.ParentThreadID {
		history.warn("descendant_lineage_incomplete")
		return historyLineageMismatch
	}
	contextCWD := meta.CWD
	if contextCWD == "" {
		contextCWD = thread.CWD
	}
	evidence := threadEvidence{threadID: thread.ID, cwd: RecordedDirectory(contextCWD), role: meta.Role, name: meta.Nickname, ownHistoryStart: meta.OwnHistoryStart, calls: make(map[string]int), patchPlans: make(map[string]eventFields)}
	for ctx.Err() == nil {
		line, err := readRecord(reader)
		if err == errRecordTooLarge || (len(line) > 0 && !evidence.accept(line)) {
			history.warn("history_record_skipped")
		}
		if err == nil || err == errRecordTooLarge {
			continue
		}
		if !errors.Is(err, io.EOF) {
			history.warn("history_read_incomplete")
		}
		break
	}
	if limited.N == 0 || ctx.Err() != nil {
		history.warn("history_limit_reached")
	}
	if evidence.incomplete() {
		history.warn("history_operation_incomplete")
	}
	history.Observations = append(history.Observations, evidence.observations...)
	return historyRead
}

var errRecordTooLarge = errors.New("rollout record exceeds size limit")

func readRecord(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	tooLarge := false
	for {
		part, err := reader.ReadSlice('\n')
		if !tooLarge && len(line)+len(part) <= maxRecordBytes {
			line = append(line, part...)
		} else {
			tooLarge = true
		}
		if err != bufio.ErrBufferFull {
			if tooLarge {
				return nil, errRecordTooLarge
			}
			return line, err
		}
	}
}
