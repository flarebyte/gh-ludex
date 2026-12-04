# Contributing to gh-ludex

See the [README](README.md#install-and-upgrade) to install and try the
extension. Run the commands below from the repository root.
The Python end-to-end tests use fixture histories and a simulated Codex CLI.

## Verify a change

Developers and AI agents should run these commands in order from the repository
root with the Flarebyte extension installed.

```sh
gh flarebyte format
gh flarebyte lint
gh flarebyte cc
gh flarebyte complex
gh flarebyte meta
gh flarebyte build
```

Review the generated metadata changes and check the build artifacts in `build/`.

Run the same test suites as [pull request CI](.github/workflows/ci.yml).

```sh
go test ./...
gh flarebyte e2e
```

To run the E2E suite directly, use `python3 -B -m unittest discover -s e2e`.

Run `gh flarebyte config validate` after editing `.gh-flarebyte.cue`.

## Update shared repository checks

Baldrick Reserve owns the Go GitHub CLI extension checks under
`shared/go/gh-extension/e2e/repo_organisation/`. For a lasting change,
edit the Reserve copy first. The files in Ludex's `e2e/repo_organisation/`
are synced copies that Arrow can replace.

After the Reserve change is published, run `gh arrow sync --dry-run` from
Ludex to preview the updates, then run `gh arrow sync` to apply them.
If a shared test file is added, renamed, or removed, update its explicit
mapping in [sync.gh-arrow.cue](sync.gh-arrow.cue) as part of the change.

## Maintain source metadata

Thoth summarizes Go source, Go tests, and Python tests in
[`thoth-meta/`](thoth-meta/). After changing these sources, run
`gh flarebyte meta` and review the generated changes. The pipelines use
Flarebyte, Thoth, Maat, Node.js 24+, and npm.

Use `gh arrow sync --dry-run` to preview pipeline updates from Baldrick
Reserve and `gh arrow sync` to apply them. The pipeline copies were verified
against a local Reserve checkout.

## Maintain the design

See [Technical design](TECHNICAL_DESIGN.md) for the code map and report flow.

Update the Flyb sources when changing documented behavior. Follow the
[design source instructions](doc/design-meta/AGENTS.md) to validate and
regenerate the [design](doc/design/gh-ludex.md).

## Release

Update `main.project.yaml` with an unused version and merge it to the
default branch. Run **Manual release** from that branch in GitHub Actions.
The workflow tests the selected commit on Linux and publishes the macOS ARM64
and Linux AMD64 extension binaries with SHA-256 checksums. Pull request CI
tests the extension natively on macOS ARM64.

If publishing fails after the tag is created, inspect the tag and any draft
release before retrying. The workflow rejects existing tags and releases.
