package tokens

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/flarebyte/gh-ludex/internal/terminal"
)

type chartKey struct {
	thread string
	turn   int
}

type chartMeasure struct {
	sum     int64
	known   bool
	missing bool
}

func (measure *chartMeasure) add(value *int64) {
	if value == nil || *value < 0 || *value > math.MaxInt64-measure.sum {
		measure.missing = true
		return
	}
	measure.sum += *value
	measure.known = true
}

func (measure chartMeasure) value() *int64 {
	if !measure.known || measure.missing {
		return nil
	}
	return &measure.sum
}

type chartTurn struct {
	key      chartKey
	agent    string
	start    *time.Time
	firstRow *time.Time
	input    chartMeasure
	output   chartMeasure
}

func (turn chartTurn) time() *time.Time {
	if turn.start != nil {
		return turn.start
	}
	return turn.firstRow
}

func chartTurns(report Report) []*chartTurn {
	byKey := make(map[chartKey]*chartTurn)
	for _, turn := range report.Turns {
		key := chartKey{thread: turn.ThreadID, turn: turn.Number}
		byKey[key] = &chartTurn{
			key: key, agent: chartAgentLabel(turn.Agent, turn.AgentRole), start: turn.StartsAt,
			input:  chartMeasure{missing: turn.InputUncertain},
			output: chartMeasure{missing: turn.OutputUncertain},
		}
	}
	for _, row := range report.Rows {
		if row.Type == "session_total" || row.Turn == nil {
			continue
		}
		key := chartKey{thread: row.ThreadID, turn: *row.Turn}
		turn := byKey[key]
		if turn == nil {
			turn = &chartTurn{key: key, agent: chartAgentLabel(row.Agent, row.AgentRole)}
			byKey[key] = turn
		}
		if row.Timestamp != nil {
			timestamp, err := time.Parse(time.RFC3339Nano, *row.Timestamp)
			if err == nil && (turn.firstRow == nil || timestamp.Before(*turn.firstRow)) {
				turn.firstRow = &timestamp
			}
		}
		if row.Request {
			turn.input.add(row.InputTokens)
			turn.output.add(row.OutputTokens)
		}
	}
	ordered := make([]*chartTurn, 0, len(byKey))
	for _, turn := range byKey {
		ordered = append(ordered, turn)
	}
	sort.Slice(ordered, func(i, j int) bool {
		left, right := ordered[i], ordered[j]
		a, b := left.time(), right.time()
		switch {
		case a == nil && b != nil:
			return false
		case a != nil && b == nil:
			return true
		case a != nil && b != nil && !a.Equal(*b):
			return a.Before(*b)
		case left.key.thread != right.key.thread:
			return left.key.thread < right.key.thread
		default:
			return left.key.turn < right.key.turn
		}
	})
	return ordered
}

func chartAgentLabel(agent string, role *string) string {
	if role == nil || *role == "" {
		return agent
	}
	return agent + " / " + *role
}

// WriteChart renders independent input and output plots on the same turn axis.
func WriteChart(output io.Writer, report Report) error {
	writer := bufio.NewWriter(output)
	writeReportHeading(writer, report)
	turns := chartTurns(report)
	if len(turns) == 0 {
		fmt.Fprintln(writer, "Input tokens by turn")
		fmt.Fprintln(writer, "Output tokens by turn")
		fmt.Fprintln(writer, "No recorded turn usage is available.")
		return writer.Flush()
	}
	agents := make(map[string]string)
	for _, turn := range turns {
		if _, known := agents[turn.key.thread]; !known {
			agents[turn.key.thread] = turn.agent
		}
	}
	keys := threadKeys(agents)
	inputKnown, inputGap := writePlot(writer, "Input tokens by turn", turns, keys, func(turn *chartTurn) *int64 {
		return turn.input.value()
	})
	outputKnown, outputGap := writePlot(writer, "Output tokens by turn", turns, keys, func(turn *chartTurn) *int64 {
		return turn.output.value()
	})
	if inputGap || outputGap {
		fmt.Fprintln(writer, "Missing turn usage is shown as '-'.")
	}
	if !inputKnown && !outputKnown {
		fmt.Fprintln(writer, "No recorded turn usage is available.")
	}
	writeThreadLegend(writer, agents, keys)
	return writer.Flush()
}

func writePlot(writer io.Writer, title string, turns []*chartTurn, keys map[string]string, measure func(*chartTurn) *int64) (known, gap bool) {
	const barWidth = 22
	labelWidth := 18
	var largest int64
	counts := make([]*int64, len(turns))
	for i, turn := range turns {
		labelWidth = max(labelWidth, min(30, len(terminal.Text(turn.agent))))
		value := measure(turn)
		counts[i] = value
		if value != nil && *value > largest {
			largest = *value
		}
	}
	fmt.Fprintln(writer, title)
	for i, turn := range turns {
		label := fmt.Sprintf("%-*s turn %-4d %s", labelWidth, terminal.ShortLabel(turn.agent, labelWidth), turn.key.turn, keys[turn.key.thread])
		cells := 0
		value := counts[i]
		if value == nil {
			gap = true
		} else {
			known = true
			if *value > 0 {
				cells = max(1, int(float64(*value)/float64(largest)*barWidth))
			}
		}
		fmt.Fprintf(writer, "  %-*s |%-*s| %s\n", labelWidth+14, label, barWidth, strings.Repeat("#", cells), terminalNumber(value))
	}
	return known, gap
}
