# gh-ludex
Session telemetry for Codex CLI

## Session audit

`gh ludex audit` reports on sessions returned by the local Codex App Server.
Codex 0.173.0 omits indexed sessions whose rollout files are missing, so
those sessions do not count toward the recent window. If checkout scope
cannot be resolved for any candidate and there are no confirmed matches,
the audit reports unknown counts.

## Source metadata

Thoth summarizes Go source, Go tests, and Python subprocess tests in
[`thoth-meta/`](thoth-meta/). From the repository root, run
`gh flarebyte meta` to refresh the YAML. The pipelines use Flarebyte,
Thoth, Maat, Node.js 24+, and npm.

Use `gh arrow sync --dry-run` to preview pipeline updates from the
Baldrick Reserve, then `gh arrow sync` to apply them. These pipeline
copies were verified against a local Reserve checkout.
