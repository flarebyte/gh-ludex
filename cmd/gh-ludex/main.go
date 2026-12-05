// Command gh-ludex is the gh ludex GitHub CLI extension.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/flarebyte/gh-ludex/internal/audit"
	"github.com/flarebyte/gh-ludex/internal/commands"
	"github.com/flarebyte/gh-ludex/internal/files"
	"github.com/flarebyte/gh-ludex/internal/report"
	"github.com/flarebyte/gh-ludex/internal/tokens"
)

const rootHelp = `Inspect local Codex CLI sessions for the current project.

Usage:
  gh ludex <command> [flags]

Commands:
  tokens     Report token usage for a session
  files      Report file activity for a session
  commands   Report recorded shell and script executions for a session
  audit      Check whether Codex and readable project sessions are available

Flags:
  --help     Show help

Run gh ludex <command> --help for command-specific options.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h")) {
		fmt.Fprint(stdout, rootHelp)
		return 0
	}

	name := args[0]
	var description string
	switch name {
	case "tokens":
		description = "Report token usage for one Codex session."
	case "files":
		description = "Report observed file activity for one Codex session."
	case "commands":
		description = "Report recorded shell and script executions for one Codex session."
	case "audit":
		description = "Check whether Codex and readable project sessions are available."
	default:
		fmt.Fprintf(stderr, "gh ludex: unknown command %q. See gh ludex --help.\n", name)
		return 2
	}

	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	session := 0
	format := "json"
	limit := 0
	if name != "audit" {
		flags.IntVar(&session, "session", session, "Session offset (default 0 for latest, -1 for previous, down to -9).")
	}
	if formats := reportFormats(name); formats != "" {
		flags.StringVar(&format, "format", format, formats)
	}
	if name == "commands" {
		flags.IntVar(&limit, "limit", 0, "Maximum entries per chart category (0 shows all).")
	}
	flags.Usage = func() {} // Print explicit help to stdout and leave parsing diagnostics on stderr.
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printCommandHelp(stdout, name, description)
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "gh ludex %s: unexpected argument %q.\n", name, flags.Arg(0))
		return 2
	}
	if session < -9 || session > 0 {
		fmt.Fprintf(stderr, "gh ludex %s: --session must be between -9 and 0.\n", name)
		return 2
	}
	if format != "json" && format != "chart" && !(name == "tokens" && format == "table") {
		fmt.Fprintf(stderr, "gh ludex %s: invalid --format %q. Use %s.\n", name, format, reportFormats(name))
		return 2
	}

	if limit < 0 || (limit > 0 && format != "chart") {
		fmt.Fprintln(stderr, "gh ludex commands: --limit must be nonnegative and requires --format chart.")
		return 2
	}

	if name == "audit" {
		return audit.Run(stdout)
	}
	return runReport(name, format, session, limit, stdout)
}

func runReport(name, format string, offset, limit int, stdout io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	envelope, history, err := report.Load(ctx, offset)
	if err != nil {
		return err.Write(stdout)
	}
	var result any
	switch name {
	case "tokens":
		tokenReport := tokens.Build(ctx, envelope, history)
		var renderErr error
		switch format {
		case "table":
			renderErr = tokens.WriteTable(stdout, tokenReport)
		case "chart":
			renderErr = tokens.WriteChart(stdout, tokenReport)
		default:
			renderErr = json.NewEncoder(stdout).Encode(tokenReport)
		}
		if renderErr != nil {
			return 1
		}
		return 0
	case "commands":
		if format == "chart" {
			if err := commands.WriteChart(ctx, stdout, envelope, history, limit); err != nil {
				return 1
			}
			return 0
		}
		result = commands.Build(ctx, envelope, history)
	case "files":
		activity := files.Aggregate(envelope.Session.ProjectRoot, history.Observations)
		if len(activity.Files) == 0 && len(activity.UnresolvedOperations) == 0 && len(envelope.Warnings) == 0 {
			envelope.Warnings = append(envelope.Warnings, "file_activity_unavailable")
		}
		if format == "chart" {
			if err := files.WriteChart(stdout, envelope, activity); err != nil {
				return 1
			}
			return 0
		}
		result = struct {
			report.Envelope
			files.Result
		}{envelope, activity}
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return 1
	}
	return 0
}

func reportFormats(name string) string {
	switch name {
	case "tokens":
		return "json, table, or chart"
	case "files", "commands":
		return "json or chart"
	default:
		return ""
	}
}

func printCommandHelp(w io.Writer, name, description string) {
	fmt.Fprintln(w, description)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Usage:\n  gh ludex %s", name)
	if name != "audit" {
		fmt.Fprint(w, " [--session <number>]")
	}
	formats := reportFormats(name)
	if formats != "" {
		fmt.Fprint(w, " [--format <format>]")
	}
	if name == "commands" {
		fmt.Fprint(w, " [--limit <n>]")
	}
	fmt.Fprintln(w, "\n\nFlags:")
	fmt.Fprintln(w, "  --help       Show help")
	if name != "audit" {
		fmt.Fprintln(w, "  --session    Defaults to 0 (latest). Use -1 for previous, down to -9.")
	}
	if formats != "" {
		fmt.Fprintf(w, "  --format     %s (default json)\n", formats)
	}
	if name == "commands" {
		fmt.Fprintln(w, "  --limit      Maximum entries per chart category (0 shows all)")
	}
	if name != "audit" {
		fmt.Fprintf(w, "\nExamples:\n  gh ludex %s\n  gh ludex %s --session -1\n", name, name)
	}
}
