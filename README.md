# gh-ludex
Session telemetry for Codex CLI

## Build locally

From the checkout, build the native executable and install it as a local
GitHub CLI extension.

```sh
go build -o gh-ludex ./cmd/gh-ludex
gh extension install .
gh ludex --help
```

With the Flarebyte extension installed, `gh flarebyte build` builds the
macOS ARM64 and Linux AMD64 distribution artifacts and writes SHA-256
checksums under `build/`.

## Release

Update `main.project.yaml` with an unused version and merge it to the
default branch. Run **Manual release** from that branch in GitHub Actions.
The workflow tests the selected commit and publishes the macOS ARM64 and
Linux AMD64 extension binaries with SHA-256 checksums.

After the first release, install it with `gh extension install flarebyte/gh-ludex`.
If publishing fails after the tag is created, inspect the tag and any draft
release before retrying. The workflow rejects existing tags and releases.

## Session audit

`gh ludex audit` reports on sessions returned by the local Codex App Server.
Codex 0.173.0 omits indexed sessions whose rollout files are missing, so
those sessions do not count toward the recent window. If checkout scope
cannot be resolved for any candidate and there are no confirmed matches,
the audit reports unknown counts.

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
retained text is at most 8 KiB.

## Source metadata

Thoth summarizes Go source, Go tests, and Python subprocess tests in
[`thoth-meta/`](thoth-meta/). From the repository root, run
`gh flarebyte meta` to refresh the YAML. The pipelines use Flarebyte,
Thoth, Maat, Node.js 24+, and npm.

Use `gh arrow sync --dry-run` to preview pipeline updates from the
Baldrick Reserve, then `gh arrow sync` to apply them. These pipeline
copies were verified against a local Reserve checkout.
