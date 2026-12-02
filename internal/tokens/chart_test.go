package tokens

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChartUsesPerThreadTurnAndIndependentGaps(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	laterRow := "2026-01-01T13:01:00+01:00"
	one, two := renderPtr(1), renderPtr(2)
	report := Report{
		Turns: []Turn{
			{ThreadID: "b", Agent: "worker", Number: 1, StartsAt: &start},
			{ThreadID: "a", Agent: "worker", Number: 1, StartsAt: &start},
			{ThreadID: "b", Agent: "worker", Number: 2},
		},
		Rows: []Row{
			{ThreadID: "a", Agent: "worker", Turn: one, Request: true, InputTokens: renderPtr(int64(3)), OutputTokens: renderPtr(int64(2))},
			{ThreadID: "a", Agent: "worker", Turn: one, Request: true, InputTokens: renderPtr(int64(4))},
			{ThreadID: "a", Agent: "worker", Turn: one, Type: "read"},
			{ThreadID: "b", Agent: "worker", Turn: one, Request: true, OutputTokens: renderPtr(int64(0))},
			{ThreadID: "b", Agent: "worker", Turn: two, Timestamp: &laterRow, Request: true, InputTokens: renderPtr(int64(1)), OutputTokens: renderPtr(int64(8))},
			{ThreadID: "total", Agent: "worker", Turn: one, Type: "session_total", Request: true, InputTokens: renderPtr(int64(999))},
			{ThreadID: "untimed", Agent: "worker", Turn: one, Type: "read"},
		},
	}
	turns := chartTurns(report)
	var order []chartKey
	var input, output []string
	for _, turn := range turns {
		order = append(order, turn.key)
		input = append(input, terminalNumber(turn.input.value()))
		output = append(output, terminalNumber(turn.output.value()))
	}
	want := []chartKey{{"a", 1}, {"b", 1}, {"b", 2}, {"untimed", 1}}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("turns = %v, want %v", order, want)
	}
	if !slices.Equal(input, []string{"7", "-", "1", "-"}) || !slices.Equal(output, []string{"-", "0", "8", "-"}) {
		t.Fatalf("input %v, output %v", input, output)
	}
	var text bytes.Buffer
	if err := WriteChart(&text, report); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Input tokens by turn", "Output tokens by turn", "Missing turn usage", "worker             turn 1", "|######################| 7", "|                      | 0", "T1 worker (a)", "T2 worker (b)"} {
		if !strings.Contains(text.String(), expected) {
			t.Fatalf("chart missing %q:\n%s", expected, &text)
		}
	}
	var again bytes.Buffer
	if err := WriteChart(&again, report); err != nil || again.String() != text.String() {
		t.Fatalf("chart changed: %v\n%s", err, &again)
	}
}

func TestChartOverflowAndEmptyState(t *testing.T) {
	turn := renderPtr(1)
	report := Report{Rows: []Row{
		{ThreadID: "a", Turn: turn, Request: true, InputTokens: renderPtr(int64(math.MaxInt64))},
		{ThreadID: "a", Turn: turn, Request: true, InputTokens: renderPtr(int64(1))},
	}}
	for _, report := range []Report{report, {}} {
		var output bytes.Buffer
		if err := WriteChart(&output, report); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), "No recorded turn usage is available.") {
			t.Fatalf("missing empty state: %s", &output)
		}
	}
}

func TestChartSortsByEarliestTimedRowWhenStartIsMissing(t *testing.T) {
	report := Report{Rows: []Row{
		{ThreadID: "a", Turn: renderPtr(1), Timestamp: renderPtr("2026-01-01T12:15:00Z")},
		{ThreadID: "b", Turn: renderPtr(1), Timestamp: renderPtr("2026-01-01T12:10:00Z")},
		{ThreadID: "a", Turn: renderPtr(1), Timestamp: renderPtr("2026-01-01T13:05:00+01:00")},
	}}
	got := chartTurns(report)
	if got[0].key.thread != "a" {
		t.Fatalf("first thread = %q, want a", got[0].key.thread)
	}
}
