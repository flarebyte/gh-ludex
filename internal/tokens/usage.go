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
