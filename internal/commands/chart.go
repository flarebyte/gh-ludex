package commands

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"

	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/session"
	"github.com/flarebyte/gh-ludex/internal/terminal"
)

// WriteChart ranks labels by the number of executions that mention them.
func WriteChart(ctx context.Context, output io.Writer, envelope report.Envelope, history session.History, limit int) error {
	result := build(ctx, envelope, history, unlimitedCommandRows)
	writer := bufio.NewWriter(output)
	terminal.WriteWrapped(writer, "Session ", result.Session.ID)
	for _, warning := range result.Warnings {
		terminal.WriteWrapped(writer, "Warning: ", warning)
	}
	fmt.Fprintln(writer, "Counts show how many recorded commands mention each item.")
	writeRanking(writer, "Command names", result.Commands, limit, func(row Execution) []string { return row.CommandNames })
	writeRanking(writer, "File paths", result.Commands, limit, func(row Execution) []string { return row.FilePaths })
	writeRanking(writer, "URLs", result.Commands, limit, chartURLs)
	return writer.Flush()
}

func chartURLs(row Execution) []string {
	var labels []string
	seen := make(map[string]bool, len(row.URLs))
	for _, raw := range row.URLs {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			continue
		}
		resource := url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: parsed.Path, RawPath: parsed.RawPath}
		label := resource.String()
		if !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	return labels
}

type rankedLabel struct {
	label string
	count int
}

func rankLabels(rows []Execution, labels func(Execution) []string) []rankedLabel {
	counts := make(map[string]int)
	for _, row := range rows {
		// Each selector returns distinct labels for the execution.
		for _, label := range labels(row) {
			counts[label]++
		}
	}
	ranked := make([]rankedLabel, 0, len(counts))
	for label, count := range counts {
		ranked = append(ranked, rankedLabel{label, count})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count != ranked[j].count {
			return ranked[i].count > ranked[j].count
		}
		return ranked[i].label < ranked[j].label
	})
	return ranked
}

func writeRanking(writer io.Writer, title string, rows []Execution, limit int, labels func(Execution) []string) {
	const barWidth = 22
	fmt.Fprintf(writer, "\n%s\n", title)
	ranked := rankLabels(rows, labels)
	if len(ranked) == 0 {
		fmt.Fprintln(writer, "  No recorded entries.")
		return
	}
	shown := len(ranked)
	if limit > 0 {
		shown = min(shown, limit)
	}
	fmt.Fprintf(writer, "  Showing %d of %d\n", shown, len(ranked))
	for _, item := range ranked[:shown] {
		cells := max(1, item.count*barWidth/ranked[0].count)
		prefix := fmt.Sprintf("  |%-*s| %6d  ", barWidth, strings.Repeat("#", cells), item.count)
		terminal.WriteWrapped(writer, prefix, item.label)
	}
}
