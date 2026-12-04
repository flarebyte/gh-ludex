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
python3 -B -m unittest discover -s e2e
```

Run `gh flarebyte config validate` after editing `.gh-flarebyte.cue`.

## Maintain source metadata

Thoth summarizes Go source, Go tests, and Python tests in
[`thoth-meta/`](thoth-meta/). After changing these sources, run
`gh flarebyte meta` and review the generated changes. The pipelines use
Flarebyte, Thoth, Maat, Node.js 24+, and npm.

Use `gh arrow sync --dry-run` to preview pipeline updates from Baldrick
Reserve and `gh arrow sync` to apply them. The pipeline copies were verified
against a local Reserve checkout.

## Maintain the design and release the extension

Update the Flyb sources when changing documented behavior. Follow the
[design source instructions](doc/design-meta/AGENTS.md) to validate and
regenerate the [design](doc/design/gh-ludex.md).

See the [release instructions](README.md#release) for versioning and the
manual GitHub Actions workflow.
