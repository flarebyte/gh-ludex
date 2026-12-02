package tokens

import (
	"encoding/json"
	"slices"
)

// usageSample represents one persisted usage event in rollout order.
type usageSample struct {
	Kind         string
	Payload      json.RawMessage
	ThreadID     string
	Attributable bool
	NewActivity  bool
}

type tokenCounts struct {
	Input           *int64
	CachedInput     *int64
	Output          *int64
	ReasoningOutput *int64
}

func (c tokenCounts) known() bool {
	return c.Input != nil || c.CachedInput != nil || c.Output != nil || c.ReasoningOutput != nil
}

type usageRequest struct {
	Index  int
	Counts tokenCounts
}

type usageGap struct {
	Index         int
	Input, Output bool
}

type usageResult struct {
	Requests []usageRequest
	Gaps     []usageGap
	Total    *tokenCounts
	Warnings []string
}

func (r *usageResult) warn(code string) {
	if !slices.Contains(r.Warnings, code) {
		r.Warnings = append(r.Warnings, code)
	}
}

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
func accountUsage(samples []usageSample) usageResult {
	var result usageResult
	observations := make([]usageObservation, len(samples))
	checkpoints := make(map[counterKey]bool)
	exact := make(map[string]int)
	firstModern := len(samples)
	for i, sample := range samples {
		observations[i] = result.read(sample)
		event := observations[i]
		if event.responseID != "" {
			if previous, exists := exact[event.responseID]; exists {
				first := &observations[previous]
				if !equalCounts(first.last.tokenCounts, event.last.tokenCounts) {
					if compare(first.last, event.last).increased || compare(first.last, event.last).decreased {
						result.warn("token_usage_conflicting_request")
					}
					first.last.tokenCounts = result.mergeCounts(first.last.tokenCounts, event.last.tokenCounts)
				}
			} else {
				exact[event.responseID] = i
				firstModern = min(firstModern, i)
			}
			if event.cumulative.hasValue() {
				checkpoints[event.cumulative.key()] = true
			}
		}
	}
	var modernBaseline counters
	if firstModern < len(observations) {
		first := observations[firstModern]
		modernBaseline = counterDelta(first.last, first.cumulative)
	}
	var previous counters
	for i, event := range observations {
		if event.responseID != "" && exact[event.responseID] != i {
			continue
		}
		before := previous
		if event.cumulative.hasValue() {
			previous = event.cumulative
			if previous.known() {
				total := previous.tokenCounts
				result.Total = &total
			}
		}
		if event.responseID != "" {
			if !event.last.known() {
				result.warn("token_usage_unattributed")
			}
			result.Requests = append(result.Requests, usageRequest{Index: i, Counts: event.last.tokenCounts})
			continue
		}
		if !event.cumulative.hasValue() && !event.last.known() {
			continue
		}
		if compare(before, event.cumulative).duplicate() {
			continue
		}
		if firstModern != len(samples) {
			accepted, uncertain := nonOverlappingLegacy(i, firstModern, event.cumulative, modernBaseline, checkpoints)
			if uncertain {
				result.warn("token_usage_overlap_ambiguous")
				result.Gaps = append(result.Gaps, usageGap{
					Index:  i,
					Input:  unknownChange(before.Input, event.cumulative.Input),
					Output: unknownChange(before.Output, event.cumulative.Output),
				})
			}
			if !accepted {
				continue
			}
		}
		attributable := samples[i].Attributable && (event.cumulative.hasValue() || samples[i].NewActivity)
		result.legacyRequest(i, attributable, before, event)
	}
	for _, request := range result.Requests {
		if request.Counts.known() {
			result.Total = nil
			break
		}
	}
	return result
}

// counterKey records nil as -1, which decoded counters cannot contain.
type counterKey [5]int64

func (c counters) key() counterKey {
	var key counterKey
	for i, value := range [5]*int64{c.Input, c.CachedInput, c.Output, c.ReasoningOutput, c.total} {
		key[i] = -1
		if value != nil {
			key[i] = *value
		}
	}
	return key
}

func nonOverlappingLegacy(index, firstModern int, cumulative, modernBaseline counters, checkpoints map[counterKey]bool) (accepted, uncertain bool) {
	if checkpoints[cumulative.key()] {
		return false, false
	}
	// A comparable cumulative checkpoint at or before the first exact
	// request's baseline can establish earlier, non-overlapping usage.
	if index < firstModern {
		relation := compare(cumulative, modernBaseline)
		if relation.shared > 0 && !relation.decreased {
			return true, false
		}
	}
	return false, true
}

func unknownChange(before, after *int64) bool {
	return before == nil || after == nil || *before != *after
}

func (r *usageResult) legacyRequest(index int, attributable bool, before counters, event usageObservation) {
	relation := compare(before, event.cumulative)
	if relation.decreased {
		r.warn("token_usage_counter_reset")
		return
	}
	if !attributable || (before.hasValue() && event.cumulative.hasValue() && !relation.increased) {
		r.warn("token_usage_unattributed")
		return
	}
	counts := event.last.tokenCounts
	if relation.increased {
		delta := counterDelta(before, event.cumulative).tokenCounts
		counts.Input = firstKnown(counts.Input, delta.Input)
		counts.Output = firstKnown(counts.Output, delta.Output)
		if !event.last.invalidCachedInput {
			counts.CachedInput = firstKnown(counts.CachedInput, delta.CachedInput)
		}
		if !event.last.invalidReasoningOutput {
			counts.ReasoningOutput = firstKnown(counts.ReasoningOutput, delta.ReasoningOutput)
		}
	}
	if counts.known() {
		r.addRequest(index, r.validateSubsets(counts))
	}
}

func (r *usageResult) mergeCounts(first, later tokenCounts) tokenCounts {
	return r.validateSubsets(tokenCounts{
		Input: firstKnown(first.Input, later.Input), CachedInput: firstKnown(first.CachedInput, later.CachedInput),
		Output: firstKnown(first.Output, later.Output), ReasoningOutput: firstKnown(first.ReasoningOutput, later.ReasoningOutput),
	})
}

func firstKnown(preferred, fallback *int64) *int64 {
	if preferred != nil {
		return preferred
	}
	return fallback
}

func (r *usageResult) addRequest(index int, counts tokenCounts) {
	if !counts.known() {
		r.warn("token_usage_unattributed")
		return
	}
	r.Requests = append(r.Requests, usageRequest{Index: index, Counts: counts})
}

func equalCounts(left, right tokenCounts) bool {
	return compare(counters{tokenCounts: left}, counters{tokenCounts: right}).duplicate() ||
		(!left.known() && !right.known())
}
