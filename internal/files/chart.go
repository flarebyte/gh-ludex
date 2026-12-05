package files

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/terminal"
)

// WriteChart renders read and edit counts on separate scales.
func WriteChart(output io.Writer, envelope report.Envelope, activity Result) error {
	writer := bufio.NewWriter(output)
	terminal.WriteWrapped(writer, "Session ", envelope.Session.ID)
	for _, warning := range envelope.Warnings {
		terminal.WriteWrapped(writer, "Warning: ", warning)
	}

	if len(activity.Files) == 0 {
		fmt.Fprintln(writer, "No recorded file activity with identifiable paths.")
	} else {
		writeFilePlot(writer, "Reads by file", activity.Files, func(file Activity) int { return file.ReadCount })
		writeFilePlot(writer, "Edits by file", activity.Files, func(file Activity) int { return file.EditCount })
		fmt.Fprintln(writer, "Files")
		for i, file := range activity.Files {
			terminal.WriteWrapped(writer, fmt.Sprintf("  F%d ", i+1), file.Path)
		}
	}

	if len(activity.UnresolvedOperations) > 0 {
		fmt.Fprintln(writer, "Unresolved operations")
		for _, operation := range activity.UnresolvedOperations {
			terminal.WriteWrapped(writer, fmt.Sprintf("  %d  ", operation.Count), operation.Description)
		}
	}
	return writer.Flush()
}

func writeFilePlot(writer io.Writer, title string, files []Activity, count func(Activity) int) {
	const barWidth = 22
	var largest int
	for _, file := range files {
		largest = max(largest, count(file))
	}
	fmt.Fprintln(writer, title)
	for i, file := range files {
		value, cells := count(file), 0
		if value > 0 {
			cells = max(1, int(float64(value)/float64(largest)*barWidth))
		}
		fmt.Fprintf(writer, "  F%-5d %-24s |%-*s| %d\n",
			i+1, terminal.ShortLabel(file.Path, 24), barWidth, strings.Repeat("#", cells), value)
	}
}
