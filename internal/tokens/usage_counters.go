package tokens

import (
	"encoding/json"
)

type counters struct {
	tokenCounts
	total                  *int64
	invalidCachedInput     bool
	invalidReasoningOutput bool
}

type usageObservation struct {
	responseID string
	last       counters
	cumulative counters
}

func (r *usageResult) read(sample usageSample) usageObservation {
	switch sample.Kind {
	case "token_usage_record":
		var record struct {
			ThreadID   string          `json:"thread_id"`
			ResponseID string          `json:"response_id"`
			Usage      json.RawMessage `json:"usage"`
			Cumulative json.RawMessage `json:"thread_token_usage"`
		}
		if err := json.Unmarshal(sample.Payload, &record); err != nil ||
			record.ThreadID == "" || record.ThreadID != sample.ThreadID || record.ResponseID == "" {
			r.warn("token_usage_invalid_record")
			return usageObservation{}
		}
		return usageObservation{record.ResponseID, r.decode(record.Usage), r.decode(record.Cumulative)}
	case "token_count":
		var record struct {
			Info *struct {
				Last       json.RawMessage `json:"last_token_usage"`
				Cumulative json.RawMessage `json:"total_token_usage"`
			} `json:"info"`
		}
		if err := json.Unmarshal(sample.Payload, &record); err != nil {
			r.warn("token_usage_invalid_record")
		}
		if record.Info != nil {
			return usageObservation{"", r.decode(record.Info.Last), r.decode(record.Info.Cumulative)}
		}
	}
	return usageObservation{}
}

func (r *usageResult) decode(raw json.RawMessage) counters {
	var fields map[string]json.RawMessage
	if len(raw) != 0 && json.Unmarshal(raw, &fields) != nil {
		r.warn("token_usage_invalid_counter")
		return counters{}
	}
	read := func(key string) *int64 {
		value, ok := fields[key]
		if !ok {
			return nil
		}
		var count *int64
		if json.Unmarshal(value, &count) != nil || (count != nil && *count < 0) {
			r.warn("token_usage_invalid_counter")
			return nil
		}
		return count
	}
	decoded := counters{
		tokenCounts: tokenCounts{
			Input: read("input_tokens"), CachedInput: read("cached_input_tokens"),
			Output: read("output_tokens"), ReasoningOutput: read("reasoning_output_tokens"),
		},
		total: read("total_tokens"),
	}
	decoded.invalidCachedInput = above(decoded.CachedInput, decoded.Input)
	decoded.invalidReasoningOutput = above(decoded.ReasoningOutput, decoded.Output)
	decoded.tokenCounts = r.validateSubsets(decoded.tokenCounts)
	return decoded
}

func (r *usageResult) validateSubsets(c tokenCounts) tokenCounts {
	if above(c.CachedInput, c.Input) {
		c.CachedInput = nil
		r.warn("token_usage_invalid_subset")
	}
	if above(c.ReasoningOutput, c.Output) {
		c.ReasoningOutput = nil
		r.warn("token_usage_invalid_subset")
	}
	return c
}

func above(subset, parent *int64) bool {
	return subset != nil && parent != nil && *subset > *parent
}

type counterComparison struct {
	decreased bool
	increased bool
	shared    int
	full      bool
}

func compare(before, after counters) counterComparison {
	result := counterComparison{full: true}
	pairs := [][2]*int64{
		{before.Input, after.Input}, {before.CachedInput, after.CachedInput},
		{before.Output, after.Output}, {before.ReasoningOutput, after.ReasoningOutput},
		{before.total, after.total},
	}
	for _, pair := range pairs {
		left, right := pair[0], pair[1]
		if left == nil || right == nil {
			result.full = result.full && left == right
			continue
		}
		result.shared++
		result.decreased = result.decreased || *right < *left
		result.increased = result.increased || *right > *left
	}
	return result
}

func (c counterComparison) duplicate() bool {
	return c.shared > 0 && c.full && !c.decreased && !c.increased
}

func (c counters) hasValue() bool { return c.known() || c.total != nil }

func counterDelta(before, after counters) counters {
	diff := func(left, right *int64) *int64 {
		if left == nil || right == nil || *right < *left {
			return nil
		}
		value := *right - *left
		return &value
	}
	return counters{
		tokenCounts: tokenCounts{
			Input: diff(before.Input, after.Input), CachedInput: diff(before.CachedInput, after.CachedInput),
			Output: diff(before.Output, after.Output), ReasoningOutput: diff(before.ReasoningOutput, after.ReasoningOutput),
		},
		total: diff(before.total, after.total),
	}
}

// accountUsage accounts for exactly one executing thread.
