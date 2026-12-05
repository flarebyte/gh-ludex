# Contributing to gh-ludex

See the [README](README.md#install-and-upgrade) to install and try the
extension. Run the commands below from the repository root.
The Python end-to-end tests use fixture histories and a simulated Codex CLI.

## Verify a change

A fresh checkout needs Git, Bash, GitHub CLI with the Flarebyte extension,
Go 1.24 or later, and Python 3. The metadata step also needs the tools listed
under [Maintain source metadata](#maintain-source-metadata).

Run the PR readiness checks from the repository root.

```sh
bash ./ready.sh
```

The script runs Flarebyte format, lint, test, cc, complex, meta, and e2e in
order. It checks that you are on a feature branch and that the working copy
of `main.project.yaml` differs from local `main` or, if absent, `origin/main`.
Any failed check gives the script a nonzero exit status. Review changes
produced by format and meta before committing.

Run `gh flarebyte build` to build separately and inspect the output in `build/`.

Run the same test suites as [pull request CI](.github/workflows/ci.yml).

```sh
go test ./...
gh flarebyte e2e
```

To run the E2E suite directly, use `python3 -B -m unittest discover -s e2e`.

Run `gh flarebyte config validate` after editing `.gh-flarebyte.cue`.

## Update shared repository checks

Baldrick Reserve owns `shared/go/gh-extension/ready.sh` and the checks under
`shared/go/gh-extension/e2e/repo_organisation/`. Make changes in Reserve
first. Arrow can replace the copies in Ludex.

The hosted source for `ready.sh` is unverified. Once the source is published
on Reserve's default branch, use the Arrow extension from the Ludex checkout.
Run `gh arrow sync --dry-run` to preview the updates, then run
`gh arrow sync` to apply them.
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
