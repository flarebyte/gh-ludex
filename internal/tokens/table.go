package tokens

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// WriteTable renders token activity in the same order as the JSON report.
func WriteTable(output io.Writer, report Report) error {
	writer := bufio.NewWriter(output)
	writeReportHeading(writer, report)
	if len(report.Rows) == 0 {
		fmt.Fprintln(writer, "No recorded token activity.")
		return writer.Flush()
	}

	agents := make(map[string]string)
	for _, row := range report.Rows {
		label := row.Agent
		if row.AgentRole != nil && *row.AgentRole != "" {
			label = *row.AgentRole
		}
		agents[row.ThreadID] = label
	}
	keys := threadKeys(agents)
	fmt.Fprintln(writer, "Time (UTC)                     Thread  Turn  Type")
	fmt.Fprintln(writer, "    Duration (ms) / Input / Cached input / Output / Reasoning output")
	for _, row := range report.Rows {
		timestamp := "-"
		if row.Timestamp != nil {
			timestamp = terminalText(*row.Timestamp)
		}
		turn := "-"
		if row.Turn != nil {
			turn = strconv.Itoa(*row.Turn)
		}
		fmt.Fprintf(writer, "%-30s %-7s %-5s %s\n", timestamp, keys[row.ThreadID], turn, terminalText(row.Type))
		fmt.Fprintf(writer, "    %s / %s / %s / %s / %s\n",
			terminalNumber(row.DurationMS), terminalNumber(row.InputTokens), terminalNumber(row.CachedInputTokens),
			terminalNumber(row.OutputTokens), terminalNumber(row.ReasoningOutputTokens))
		writeWrapped(writer, "    ", row.Description)
	}
	writeThreadLegend(writer, agents, keys)
	return writer.Flush()
}

func writeReportHeading(writer io.Writer, report Report) {
	writeWrapped(writer, "Session ", report.Session.ID)
	for _, warning := range report.Warnings {
		writeWrapped(writer, "Warning: ", warning)
	}
	if report.CurrentCodebaseSizeBytes != nil {
		fmt.Fprintf(writer, "Current tracked checkout size: %d bytes\n", *report.CurrentCodebaseSizeBytes)
	}
}

func terminalNumber(value *int64) string {
	if value == nil {
		return "-"
	}
	return strconv.FormatInt(*value, 10)
}

func threadKeys(agents map[string]string) map[string]string {
	ids := make([]string, 0, len(agents))
	for id := range agents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	keys := make(map[string]string, len(ids))
	for index, id := range ids {
		keys[id] = fmt.Sprintf("T%d", index+1)
	}
	return keys
}

func writeThreadLegend(writer io.Writer, agents, keys map[string]string) {
	ids := make([]string, 0, len(keys))
	for id := range keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	fmt.Fprintln(writer, "Threads")
	for _, id := range ids {
		prefix := "  " + keys[id] + " "
		writeWrapped(writer, prefix, agents[id]+" ("+id+")")
	}
}

func terminalText(text string) string {
	quoted := strconv.QuoteToASCII(text)
	return quoted[1 : len(quoted)-1]
}

func shortTerminalLabel(text string, width int) string {
	escaped := terminalText(text)
	if len(escaped) <= width {
		return escaped
	}
	var label strings.Builder
	for len(text) != 0 {
		unit, rest := escapedUnit(text)
		if label.Len()+len(unit)+3 > width {
			break
		}
		label.WriteString(unit)
		text = rest
	}
	return label.String() + "..."
}

func writeWrapped(writer io.Writer, prefix, text string) {
	const lineWidth = 78
	fmt.Fprint(writer, prefix)
	column := len(prefix)
	for len(text) != 0 {
		unit, rest := escapedUnit(text)
		if column+len(unit) > lineWidth {
			fmt.Fprint(writer, "\n", strings.Repeat(" ", len(prefix)))
			column = len(prefix)
		}
		fmt.Fprint(writer, unit)
		column += len(unit)
		text = rest
	}
	fmt.Fprintln(writer)
}

func escapedUnit(text string) (string, string) {
	_, size := utf8.DecodeRuneInString(text)
	return terminalText(text[:size]), text[size:]
}
