# Technical design

Ludex reads the local Codex session index and rollout files to report activity
for the current project. The [project specification](doc/design/gh-ludex.md)
defines command behavior and output contracts. See [Contributing](CONTRIBUTING.md)
for local checks.

## Code map

| Location | Responsibility |
| --- | --- |
| [`cmd/gh-ludex`](cmd/gh-ludex) | CLI arguments, command dispatch, output streams, and exit status |
| [`internal/project`](internal/project) | Checkout matching and measurement of Git-tracked file sizes |
| [`internal/session`](internal/session) | Codex App Server requests, session selection, rollout reading, and conversion to observations |
| [`internal/report`](internal/report) | Session metadata, shared report loading, and discovery errors |
| [`internal/audit`](internal/audit) | Codex availability and session readability checks |
| [`internal/tokens`](internal/tokens), [`internal/files`](internal/files), [`internal/commands`](internal/commands) | Report-specific aggregation and rendering |
| [`internal/terminal`](internal/terminal) | Shared terminal text escaping, wrapping, and label shortening |

## Report flow

1. The CLI parses the command and offset. Reports default to offset `0`, the
   latest eligible indexed project session.
2. `report.Load` resolves the current checkout and uses the local Codex App
   Server over stdio. Discovery pages through the index, matches threads to the
   checkout, and ranks up to ten active `cli` and `vscode` roots.
3. Once a root is selected, Ludex requests its indexed descendants and reads
   the available rollouts. Descendant activity contributes to the selected
   root's report. Standalone scripted runs have no report offset.
4. The report package supplies session metadata and warnings alongside the
   observations. The command-specific package aggregates the result. Reports
   use JSON by default. `tokens`, `files`, and `commands` all support
   `--format chart`. `tokens` also supports `--format table`. The command
   chart accepts `--limit` to cap the entries shown per category.

## Handling incomplete history

Selection uses the Codex index, so it can select a session whose rollout cannot
be read. If discovery cannot resolve the offset, the CLI returns a versioned
JSON error and exits nonzero. If a session is selected, the report preserves
the available evidence and includes warnings for gaps, such as unreadable
rollouts or incomplete descendant lineage.

Audit shares checkout matching and session selection with the reports and
checks the readability of the selected window. [E2E tests](e2e) exercise the
built CLI against a simulated App Server and fixture histories.
