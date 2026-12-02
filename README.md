# gh-ludex

Ludex is a GitHub CLI extension that reports file activity, token usage,
and command executions from local Codex sessions for the current project.

## Build locally

Source builds require Git, GitHub CLI, and Go 1.24 or newer. From the
Ludex checkout, build and install the native executable.

```sh
go build -o gh-ludex ./cmd/gh-ludex
gh extension install .
```

Reports require Codex on your PATH and readable local session history.
From the checkout you want to inspect, check what's available.

```sh
gh ludex audit
```

With the Flarebyte extension installed, `gh flarebyte build` builds the
macOS ARM64 and Linux AMD64 distribution artifacts and writes SHA-256
checksums under `build/`.

## Release

Update `main.project.yaml` with an unused version and merge it to the
default branch. Run **Manual release** from that branch in GitHub Actions.
The workflow tests the selected commit on Linux and publishes the macOS ARM64
and Linux AMD64 extension binaries with SHA-256 checksums. Pull request CI
tests the extension natively on macOS ARM64.

After the first release, install it with `gh extension install flarebyte/gh-ludex`.
If publishing fails after the tag is created, inspect the tag and any draft
release before retrying. The workflow rejects existing tags and releases.

## Session audit

`gh ludex audit` reports on sessions returned by the local Codex App Server.
Codex 0.173.0 omits indexed sessions whose rollout files are missing, so
those sessions do not count toward the recent window. When there are no
confirmed matches and at least one candidate's checkout scope is unresolved,
the audit reports unknown counts.

Report offsets range from `0` for the latest indexed project session to
`-9` for the tenth most recent. When history is incomplete, reports preserve
available results and include warnings about gaps.

## File activity

Run `gh ludex files --session 0` for the latest indexed project session, or
use `--session -1` for the previous one. The JSON report includes file reads
and successful edits identifiable in the selected session and its recorded
descendants. Paths are relative to the checkout where possible. File sizes
reflect the files at invocation time.

## Token history

Run `gh ludex tokens --session 0` for recorded token usage by thread and
request. Counts and timings can be null when the rollout lacks enough
evidence. The report also measures the current size of Git-tracked regular
files in the checkout. Add `--format table` for a chronological view or
`--format chart` for separate input and output plots by turn. A dash marks
unavailable data and zero marks a recorded zero.

## Command executions

Run `gh ludex commands --session 0` for recorded shell and script
executions, including output size and retention where supported by the
log. The command text is shown, and recorded output stays out of the report.
Token estimates use a local tokenizer for supported recorded models when
retained text is at most 8 KiB. Command reports include a warning when
the 8 MiB limit for encoded command rows is reached.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and routine
maintenance, and the [generated design](doc/design/gh-ludex.md) for the
project specification.
