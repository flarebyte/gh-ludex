# gh-ludex

Ludex is a GitHub CLI extension that reports file activity, token usage,
and command executions from local Codex sessions for the current project.

![Android inspecting android](./gh-ludex-hero.jpg)

## Install and upgrade

Install Ludex with GitHub CLI.

```sh
gh extension install flarebyte/gh-ludex
```

To upgrade an existing installation, run the following command.

```sh
gh extension upgrade ludex
```

Reports require Codex on your PATH and readable local session history.
From the checkout you want to inspect, check what's available.

```sh
gh ludex audit
```

## Session audit

`gh ludex audit` reports on sessions returned by the local Codex App Server.
Codex 0.173.0 omits indexed sessions whose rollout files are missing, so
those sessions do not count toward the recent window. When there are no
confirmed matches and at least one candidate's checkout scope is unresolved,
the audit reports unknown counts.

Report offsets range from `0` for the latest indexed project session to
`-9` for the tenth most recent. Reports default to `0`. When history is
incomplete, reports preserve available results and include warnings about gaps.

## File activity

Run `gh ludex files` for the latest indexed project session, or
use `--session -1` for the previous one. The JSON report includes file reads
and successful edits identifiable in the selected session and its recorded
descendants. Paths are relative to the checkout where possible. File sizes
reflect the files at invocation time. Use `gh ludex files --session -1 --format chart`
to plot read and edit counts by path for the previous session.

## Token history

Run `gh ludex tokens` for recorded token usage by thread and
request. Counts and timings can be null when the rollout lacks enough
evidence. The report also measures the current size of Git-tracked regular
files in the checkout. Add `--format table` for a chronological view or
`--format chart` for separate input and output plots by turn. A dash marks
unavailable data and zero marks a recorded zero.

## Command executions

Run `gh ludex commands` for recorded shell and script
executions, including output size and retention where supported by the
log. The command text is shown, and recorded output stays out of the report.
Command report schema version 2 provides `capturedOutputTokensEstimate` as
a rough count of word runs, punctuation, and symbols in the output saved by
Codex. It replaces `modelOutputTokensEstimate` and `tokenizer`. Command
reports include a warning when the 8 MiB limit for encoded command rows is reached.

Run `gh ludex commands --format chart --limit 10` to rank command names,
file paths, and URLs by how many recorded command rows mention them. Omit
`--limit` to show every entry. The URL chart groups by scheme, host, and
path and omits userinfo, query strings, and fragments.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and routine
maintenance, and the [generated design](doc/design/gh-ludex.md) for the
project specification.
