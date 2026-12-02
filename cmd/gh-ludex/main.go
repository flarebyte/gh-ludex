// Command gh-ludex is the gh ludex GitHub CLI extension.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/flarebyte/gh-ludex/internal/audit"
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
	if name != "audit" {
		flags.IntVar(&session, "session", session, "Required session offset (0 for latest, -1 for previous, down to -9).")
	}
	if name == "tokens" {
		flags.StringVar(&format, "format", format, "Output format: json, table, or chart (default json).")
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
	if name != "audit" {
		if !hasSessionFlag(flags) {
			fmt.Fprintf(stderr, "gh ludex %s: --session is required.\n", name)
			return 2
		}
		if session < -9 || session > 0 {
			fmt.Fprintf(stderr, "gh ludex %s: --session must be between -9 and 0.\n", name)
			return 2
		}
	}
	if name == "tokens" && format != "json" && format != "table" && format != "chart" {
		fmt.Fprintf(stderr, "gh ludex tokens: invalid --format %q. Use json, table, or chart.\n", format)
		return 2
	}

	if name == "audit" {
		return audit.Run(stdout)
	}

	fmt.Fprintf(stderr, "gh ludex %s: not implemented yet.\n", name)
	return 1
}

func hasSessionFlag(flags *flag.FlagSet) bool {
	found := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "session" {
			found = true
		}
	})
	return found
}

func printCommandHelp(w io.Writer, name, description string) {
	fmt.Fprintln(w, description)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Usage:\n  gh ludex %s", name)
	if name != "audit" {
		fmt.Fprint(w, " --session <number>")
	}
	if name == "tokens" {
		fmt.Fprint(w, " [--format <format>]")
	}
	fmt.Fprintln(w, "\n\nFlags:")
	fmt.Fprintln(w, "  --help       Show help")
	if name != "audit" {
		fmt.Fprintln(w, "  --session    Required offset. Use 0 for latest, -1 for previous, down to -9.")
	}
	if name == "tokens" {
		fmt.Fprintln(w, "  --format     json (default), table, or chart")
	}
	if name != "audit" {
		fmt.Fprintf(w, "\nExamples:\n  gh ludex %s --session 0\n  gh ludex %s --session -1\n", name, name)
	}
}
