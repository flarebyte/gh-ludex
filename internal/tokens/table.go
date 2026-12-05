package tokens

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/flarebyte/gh-ludex/internal/terminal"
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
			timestamp = terminal.Text(*row.Timestamp)
		}
		turn := "-"
		if row.Turn != nil {
			turn = strconv.Itoa(*row.Turn)
		}
		fmt.Fprintf(writer, "%-30s %-7s %-5s %s\n", timestamp, keys[row.ThreadID], turn, terminal.Text(row.Type))
		fmt.Fprintf(writer, "    %s / %s / %s / %s / %s\n",
			terminalNumber(row.DurationMS), terminalNumber(row.InputTokens), terminalNumber(row.CachedInputTokens),
			terminalNumber(row.OutputTokens), terminalNumber(row.ReasoningOutputTokens))
		terminal.WriteWrapped(writer, "    ", row.Description)
	}
	writeThreadLegend(writer, agents, keys)
	return writer.Flush()
}

func writeReportHeading(writer io.Writer, report Report) {
	terminal.WriteWrapped(writer, "Session ", report.Session.ID)
	for _, warning := range report.Warnings {
		terminal.WriteWrapped(writer, "Warning: ", warning)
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
		terminal.WriteWrapped(writer, prefix, agents[id]+" ("+id+")")
	}
}
