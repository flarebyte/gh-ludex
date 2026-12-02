package commands

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

const persistedOutputMarker = "\n... command output truncated for persistence ...\n"
const persistedOutputLimit = 64 * 1024

var execFrame = regexp.MustCompile(`\A(?:Chunk ID: [0-9a-fA-F]+\r?\n)?Wall time: [0-9]+(?:\.[0-9]+)? seconds\r?\n(?:Process (?:exited with code (-?[0-9]+)|running with session ID ([0-9]+))\r?\n)?(?:Original token count: [0-9]+\r?\n)?(?:Final output|Output):(?:\r?\n|\z)`)
var outputMarker = regexp.MustCompile(`…[1-9][0-9]* (?:tokens|bytes) truncated…|(?:\A|\r?\n)\.\.\. [1-9][0-9]* bytes omitted \.\.\.(?:\r?\n|\z)`)
var outputNotice = regexp.MustCompile(`\AWarning: truncated output \(original token count: [0-9]+\)\r?\n(?:Total output lines: [0-9]+\r?\n\r?\n)?`)

type modelOutput struct {
	body     string
	ok       bool
	launched bool
	outcome  string
}

func readModelOutput(raw json.RawMessage) modelOutput {
	text, ok := outputText(raw)
	if !ok {
		return modelOutput{}
	}
	frame := execFrame.FindStringSubmatch(text)
	if len(frame) == 0 {
		return modelOutput{}
	}
	result := modelOutput{body: text[len(frame[0]):], ok: true}
	if frame[2] != "" {
		result.launched, result.outcome = true, "in_progress"
	} else if code, err := strconv.ParseInt(frame[1], 10, 32); err == nil && code >= 0 {
		result.launched, result.outcome = true, "failed"
		if code == 0 {
			result.outcome = "completed"
		}
	}
	return result
}

type textContent struct {
	Type string  `json:"type"`
	Text *string `json:"text"`
}

func outputText(raw json.RawMessage) (string, bool) {
	var text *string
	if json.Unmarshal(raw, &text) == nil && text != nil {
		return *text, true
	}
	var item textContent
	if json.Unmarshal(raw, &item) == nil && item.Type == "input_text" && item.Text != nil {
		return *item.Text, true
	}
	var items []textContent
	if json.Unmarshal(raw, &items) == nil && len(items) == 1 && items[0].Type == "input_text" && items[0].Text != nil {
		return *items[0].Text, true
	}
	return "", false
}

func completeOutputBytes(output *string) *int64 {
	// Codex caps current persisted output at 64 KiB. A smaller aggregate
	// without omission evidence can establish the captured full command output.
	if output == nil || len(*output) >= persistedOutputLimit ||
		strings.Contains(*output, persistedOutputMarker) ||
		outputNotice.MatchString(*output) || outputMarker.MatchString(*output) {
		return nil
	}
	n := int64(len(*output))
	return &n
}

func (r *Report) measure(row *Execution, retained modelOutput, aggregate *string, model string) {
	if !retained.ok {
		r.warn("command_output_incomplete")
		return
	}
	segments := []string{retained.body}
	omitted := false
	if row.OutputBytes == nil || aggregate == nil || retained.body != *aggregate {
		notice := outputNotice.FindStringIndex(retained.body)
		body := retained.body
		if notice != nil {
			body = body[notice[1]:]
			omitted = true
		}
		markers := outputMarker.FindAllStringIndex(body, -1)
		if len(markers) != 0 {
			omitted = true
			segments = make([]string, 0, len(markers)+1)
			start := 0
			for _, marker := range markers {
				segments = append(segments, body[start:marker[0]])
				start = marker[1]
			}
			segments = append(segments, body[start:])
		} else {
			segments = []string{body}
		}
	}
	var retainedBytes int64
	for _, segment := range segments {
		retainedBytes += int64(len(segment))
	}
	row.ModelOutputBytes = &retainedBytes
	if omitted {
		row.Truncated = &omitted
	}
	if full := row.OutputBytes; full != nil {
		switch {
		case retainedBytes > *full || (retainedBytes == *full &&
			(omitted || (aggregate != nil && retained.body != *aggregate))):
			r.warn("command_output_conflict")
			row.Truncated = nil
		default:
			truncated := retainedBytes < *full
			row.Truncated = &truncated
			if *full > 0 {
				percent := float64(retainedBytes) / float64(*full) * 100
				row.RetainedPercent = &percent
			}
		}
	} else {
		r.warn("command_output_incomplete")
	}
	estimate, encoding, limited := estimateTokens(model, segments)
	row.ModelOutputTokensEstimate, row.Tokenizer = estimate, encoding
	if limited {
		r.warn("command_token_estimate_unavailable")
	}
}
