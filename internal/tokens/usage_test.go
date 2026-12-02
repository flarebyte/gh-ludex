package tokens

import (
	"encoding/json"
	"slices"
	"testing"
)

func legacy(last, cumulative string, attributable bool) usageSample {
	return usageSample{
		Kind: "token_count", ThreadID: "root", Attributable: attributable,
		Payload: json.RawMessage(`{"info":{"last_token_usage":` + last + `,"total_token_usage":` + cumulative + `}}`),
	}
}

func exact(responseID, usage, cumulative string) usageSample {
	return usageSample{
		Kind: "token_usage_record", ThreadID: "root",
		Payload: json.RawMessage(`{"thread_id":"root","response_id":"` + responseID +
			`","usage":` + usage + `,"thread_token_usage":` + cumulative + `}`),
	}
}

func requireCount(t *testing.T, value *int64, expected int64) {
	t.Helper()
	if value == nil || *value != expected {
		t.Fatalf("count = %v, want %d", value, expected)
	}
}

func TestAccountUsageLegacyDuplicateDeltaAndReset(t *testing.T) {
	start := `{"input_tokens":4,"output_tokens":2}`
	next := `{"input_tokens":8,"output_tokens":5}`
	reset := `{"input_tokens":1,"output_tokens":1}`
	result := accountUsage([]usageSample{
		legacy("null", start, false),
		legacy(`{"input_tokens":4,"output_tokens":3}`, next, true),
		legacy(`{"input_tokens":4,"output_tokens":3}`, next, true),
		legacy(`{"input_tokens":1,"output_tokens":1}`, reset, true),
		legacy("null", `{"input_tokens":4,"output_tokens":1}`, true),
	})
	if len(result.Requests) != 2 || result.Requests[0].Index != 1 || result.Requests[1].Index != 4 || result.Total != nil {
		t.Fatalf("unexpected result: %+v", result)
	}
	requireCount(t, result.Requests[0].Counts.Input, 4)
	requireCount(t, result.Requests[0].Counts.Output, 3)
	requireCount(t, result.Requests[1].Counts.Input, 3)
	requireCount(t, result.Requests[1].Counts.Output, 0)
	if !slices.Contains(result.Warnings, "token_usage_counter_reset") {
		t.Fatal("missing reset warning")
	}
}

func TestAccountUsageExactDedupAndSubsets(t *testing.T) {
	usage := `{"input_tokens":0,"cached_input_tokens":2,"output_tokens":4,"reasoning_output_tokens":6}`
	wrongThread := exact("wrong", usage, "{}")
	wrongThread.ThreadID = "child"
	result := accountUsage([]usageSample{
		exact("first", usage, "{}"), wrongThread,
		exact("first", usage, "{}"), exact("second", usage, "{}"),
	})
	if len(result.Requests) != 2 || result.Requests[0].Index != 0 || result.Requests[1].Index != 3 {
		t.Fatalf("request identity was lost: %+v", result)
	}
	for _, request := range result.Requests {
		requireCount(t, request.Counts.Input, 0)
		requireCount(t, request.Counts.Output, 4)
		if request.Counts.CachedInput != nil || request.Counts.ReasoningOutput != nil {
			t.Fatalf("unexpected subsets: %+v", request.Counts)
		}
	}
	if !slices.Contains(result.Warnings, "token_usage_invalid_subset") ||
		!slices.Contains(result.Warnings, "token_usage_invalid_record") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
}

func TestAccountUsageKeepsOnlyProvenNonOverlappingLegacyRequests(t *testing.T) {
	first := `{"input_tokens":3,"output_tokens":2}`
	last := `{"input_tokens":5,"output_tokens":4}`
	shared := `{"input_tokens":8,"output_tokens":6}`
	uncertain := `{"input_tokens":9,"output_tokens":6}`
	result := accountUsage([]usageSample{
		legacy(first, first, true),
		legacy(last, shared, true),
		exact("shared", last, shared),
		legacy(`{"input_tokens":1}`, uncertain, true),
	})
	if len(result.Requests) != 2 || result.Requests[0].Index != 0 || result.Requests[1].Index != 2 {
		t.Fatalf("mixed request attribution = %+v", result)
	}
	if !slices.Contains(result.Warnings, "token_usage_overlap_ambiguous") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
}

func TestAccountUsageUntimedFallbackAndRateOnlyRecord(t *testing.T) {
	result := accountUsage([]usageSample{
		legacy("null", `{"input_tokens":7,"output_tokens":4}`, true),
		{Kind: "token_count", Payload: json.RawMessage(`{"info":null}`)},
	})
	if len(result.Requests) != 0 || result.Total == nil {
		t.Fatalf("expected one fallback total: %+v", result)
	}
	requireCount(t, result.Total.Input, 7)
	requireCount(t, result.Total.Output, 4)
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %v", result.Warnings)
	}
}

func TestAccountUsageDoesNotReplaceInvalidRecordedSubset(t *testing.T) {
	result := accountUsage([]usageSample{
		legacy("null", `{"input_tokens":5,"cached_input_tokens":1}`, true),
		legacy(`{"input_tokens":3,"cached_input_tokens":4}`,
			`{"input_tokens":8,"cached_input_tokens":2}`, true),
	})
	if len(result.Requests) != 1 {
		t.Fatalf("expected one request: %+v", result)
	}
	requireCount(t, result.Requests[0].Counts.Input, 3)
	if result.Requests[0].Counts.CachedInput != nil || !slices.Contains(result.Warnings, "token_usage_invalid_subset") {
		t.Fatalf("invalid recorded subset was replaced: %+v", result)
	}
}

func TestAccountUsageDoesNotChargeRepeatedLastOnlyEvidence(t *testing.T) {
	first := legacy(`{"input_tokens":3}`, "null", true)
	first.NewActivity = true
	second := legacy(`{"input_tokens":3}`, "null", true)
	result := accountUsage([]usageSample{first, second})
	if len(result.Requests) != 1 || result.Requests[0].Index != 0 ||
		!slices.Contains(result.Warnings, "token_usage_unattributed") {
		t.Fatalf("last-only evidence billed multiple requests: %+v", result)
	}
}

func TestAccountUsageFillsMissingExactCountersFromDuplicate(t *testing.T) {
	result := accountUsage([]usageSample{
		exact("r", `{"input_tokens":3}`, "{}"),
		exact("r", `{"input_tokens":3,"output_tokens":2}`, "{}"),
	})
	if len(result.Requests) != 1 || result.Requests[0].Index != 0 {
		t.Fatalf("unexpected duplicate attribution: %+v", result)
	}
	requireCount(t, result.Requests[0].Counts.Output, 2)
}
