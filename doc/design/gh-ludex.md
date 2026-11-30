# gh ludex Design

Current specification for the Codex CLI session telemetry extension.

## Behavior and open questions

### Introduction

#### Scope

`gh ludex` is a GitHub CLI extension for inspecting locally persisted Codex CLI session telemetry. The first command reports input and output token use for one selected recent project session. The second command reports observed file activity across recent project sessions. The third reports recorded command executions and how much of their output reached the model. The audit command checks local Codex and project session availability.

Specification rows distinguish agreed behavior, proposals, observed Codex fields and the chart dependency review. The TypeScript examples illustrate proposed JSON shapes for a Go implementation.

[Codex App Server thread listing](https://learn.chatgpt.com/docs/app-server#list-threads-with-pagination--filters)

### Specification

#### Specification

| concept | description | id | status |
| --- | --- | --- | --- |
| cli | Implement a Go GitHub CLI extension invoked as gh ludex. | cli.extension | agreed |
| cli | Provide three report subcommands for token history, file activity and command execution, plus an audit command. | cli.commands | agreed |
| cli | Use JSON as the default output for token history. | cli.json | agreed |
| cli | Run gh ludex tokens --session <number> to report one project session. Pass 0 for the most recent session and -1 for the preceding one, down to -9 within the retained selection. The session argument is required. Reject invalid or unavailable numbers with a diagnostic and a nonzero exit status. | cli.tokens | agreed |
| cli | The token JSON envelope contains schemaVersion and a single session object. The session includes its ID, timestamps, recorded Git commit when available and a flat rows array in chronological order. Each row includes executing thread ID, agent, turn, timestamp, durationMs, a high-level type, a concise description and token counts. Keep token counts as integers or null for unavailable values. Write diagnostics to stderr. | cli.schema | proposed |
| sessions | Identify the latest Codex CLI session in the current project and up to nine preceding sessions. | sessions.project | agreed |
| sessions | Use the canonical nearest Git checkout root at invocation and at the session working directory. Include subdirectories of that checkout and keep linked worktrees, nested repositories and independent clones distinct. | sessions.checkout | proposed |
| sessions | Use local Codex App Server thread/list for discovery. Its cwd filter is exact. Page through eligible sources newest first and filter matches by checkout before applying the limit. Deduplicate by thread ID. | sessions.discovery | proposed |
| sessions | Rank sessions by most recent recorded activity using updatedAt so resumed work can move an existing session forward. Keep ties deterministic by ID and examine all candidates tied at the cutoff. | sessions.recency | proposed |
| sessions | Use the selected thread IDs to read locally persisted Codex JSONL through a version-aware reader. A session with unavailable usage can still appear with unknown counts. | sessions.history | proposed |
| tokens.history | Show input and output token usage over time so users can study changes as the codebase grows. Historical repository size may be unavailable. | tokens.history | agreed |
| tokens.attribution | Provide ordered rows with input and output tokens, a concise human-readable description and a high-level type based on Codex JSONL. Summarize related actions in the description, such as reading source, calling a tool or editing a file. | tokens.operations | agreed |
| tokens.attribution | Codex JSONL token_count events expose info.last_token_usage and cumulative info.total_token_usage. Usage includes cached_input_tokens and reasoning_output_tokens where recorded. | tokens.counters | observed |
| tokens.attribution | Codex JSONL uses call_id to correlate tool calls with results and records task boundaries. | tokens.calls | observed |
| tokens.attribution | Emit one row per observed model request group when the evidence supports that boundary. Summarize associated operations in the row description and report the usage once. Use a descriptive row with null counters for significant activity with no attributable usage. | tokens.attribution | proposed |
| tokens.attribution | Pair calls and results by call_id within the session. Merge adjacent operations of the same kind within an attributable group. Use deterministic descriptions and preserve ambiguous run_command entries as unknown commands. | tokens.grouping | proposed |
| tokens.subagents | Label each row with the executing agent. Use main for the root thread, the recorded agent name or role for a child and subagent if neither was recorded. Describe delegations and distinct results in timeline order when observed. | tokens.subagent-step | agreed |
| tokens.subagents | Use the executing thread ID to keep usage distinct when agents share a name. Report each request once under the agent that ran it. Preserve unknown child usage as null when only the delegation is known and exclude child usage from parent totals. | tokens.subagent-usage | agreed |
| tokens.attribution | Use last_token_usage with the cumulative snapshot to recognize new usage. Deduplicate repeated snapshots. Derive a delta only from comparable, monotonic cumulative counters and keep ambiguous counts unknown. | tokens.dedup | proposed |
| tokens.attribution | Report cached input as a subset of total input and reasoning output as a subset of total output where recorded. Never add these subsets again to the parent counts. | tokens.cached | proposed |
| tokens.history | Derive per-turn and session summaries from attributable usage without counting the same counters twice. When a recorded thread total is available but its usage cannot be fully attributed, emit a session_total row for that thread in place of its per-group token counts. Keep descriptive rows and leave their counters null in that case. | tokens.totals | proposed |
| tokens.history | Retain the Git commit ID in session metadata when recorded for future historical size reconstruction. Historical size is unknown when the relevant snapshot or measurement is unavailable. | tokens.checkout-size | proposed |
| cli | Offer table and chart as explicit alternate formats for the selected session. Plot separate compact input and output charts in turn order. Use a gap when a turn total is unavailable. | cli.chart | proposed |
| cli | Go asciigraph v0.10.0 received a PASS in a direct-only Pulse review with zero advisories and flags and no dependencies. It is a candidate for terminal charting. | cli.chart-dependency | reviewed |
| files | Expose file activity as gh ludex files with JSON as the default. Use the same current-project session selection as the token command with the latest session and up to nine preceding sessions. | files.command | agreed |
| files | Aggregate observed reads and successful edits by normalized file path. Count at most once per file and category within an operation. | files.counts | agreed |
| files | Resolve a recorded file path against the operation's effective working directory when known. Report paths inside the project relative to its root, and paths outside the project as absolute paths. | files.paths | agreed |
| files | Report unresolved operations separately from per-file counts and describe the limits of the recorded evidence. Leave unattributed activity out of per-file counts, and exclude failed edits from edit counts. | files.observability | agreed |
| files | Report sizeBytes as the byte size of the current regular file when it can be obtained at invocation. An empty file has size 0. Use null if the file is missing, is not regular or its size cannot be obtained. The size describes the file at invocation. | files.size | agreed |
| commands | Expose gh ludex commands with JSON output by default. Use the shared selection of up to 10 project sessions and include recorded descendant thread executions where available. | commands.scope | agreed |
| commands | Emit one row per recorded shell or script execution, including its recorded command text, session ID and executing thread ID. Include agent role, working directory and outcome when recorded. Preserve repeated executions and pair calls with results by ID within each thread. | commands.entries | agreed |
| commands | Report outputBytes for the complete command output when its size is known, and modelOutputBytes for the retained command output in the model-facing tool result. Measure UTF-8 bytes and exclude tool metadata and truncation notices from both counts. | commands.bytes | agreed |
| commands | Report modelOutputTokensEstimate for the retained command output using a tokenizer applicable to the recorded model. Identify the tokenizer used. Leave the estimate null when the text or tokenizer is unavailable. Request-level usage counters cannot identify exact command-output token counts. | commands.tokens | agreed |
| commands | Report truncated as true or false when the record establishes whether output was omitted, and null when evidence is insufficient. Calculate retainedPercent as 100 times modelOutputBytes divided by outputBytes when both are known and outputBytes is positive. Use null otherwise. | commands.truncation | agreed |
| commands | Keep known fields when output or descendant history is missing. Preserve zero for known empty output, use null for unavailable measurements and never reconstruct omitted output from a truncation marker. | commands.coverage | agreed |
| commands | A future token retention percentage can use the same tokenizer for full and retained output when both texts are available. The byte retention percentage measures retained output even when token estimates are unavailable. | commands.token-retention | proposed |
| tokens.attribution | Keep timestamp as the UTC time of the usage event or activity record. For a usage row, durationMs is elapsed wall-clock time from the first reliably associated event to the usage event. For an activity-only row, use the recorded duration or a matched start and end. Use null when the interval cannot be established or the row is a session total. Durations can overlap across agents. | tokens.duration | proposed |
| cli | Support gh ludex --help and --help on tokens, files, commands and audit. Show a short purpose, usage, arguments, flags, defaults and examples as applicable. Token help explains the required --session offset with 0 and -1 examples. Help exits successfully without needing Codex or session data. | cli.help | agreed |
| cli.audit | Provide gh ludex audit to check whether Codex is on PATH and runnable and whether readable Codex sessions are available for the current project. Use the report commands’ project matching and session eligibility rules. | cli.audit | agreed |
| cli.audit | Emit JSON by default with schemaVersion, a Codex check that includes the version when available, and a project session check with the number of readable eligible sessions in the recent selection. Distinguish a missing CLI, a failed version check, unavailable history and no matching sessions. An unavailable check has an unknown count. | cli.audit-output | proposed |
| cli.audit | Exit 0 when Codex is runnable and at least one readable eligible session is found. Exit 1 when readiness cannot be confirmed and still emit the structured results. Inspect local data without starting a model session, changing stored history or requesting login. | cli.audit-exit | proposed |

### Unresolved decisions

#### Open Questions

| concept | id | question |
| --- | --- | --- |
| sessions | sessions.exec | Should scripted codex exec sessions be included with interactive Codex CLI sessions? |
| sessions | sessions.archive | Should archived sessions count toward the recent-session limit? |
| sessions | sessions.non-git | Should invocation outside Git use the exact working directory or require a Git checkout? |
| sessions | sessions.compatibility | Which Codex versions and JSONL layouts are supported? |
| tokens.history | tokens.size | Which codebase size metric and source snapshot should historical comparisons use when a commit is available? |

## Verification and examples

### Acceptance scenarios

#### Acceptance Scenarios

| concept | expected | id | scenario |
| --- | --- | --- | --- |
| sessions | Only sessions in the current checkout qualify, including ordinary child paths. | sessions.isolation | History contains sessions in the checkout root, child paths, a nested repository and an unrelated checkout. |
| sessions | Continue paging until the latest ten unique matches are known or eligible history is exhausted. | sessions.pagination | The newest page contains fewer than ten matching sessions but later pages contain more. |
| sessions | The older session moves ahead and appears once. | sessions.recency | An older session is resumed and its recorded activity later exceeds a newer session's timestamp. |
| sessions | Return an empty result or only the recorded matches. | sessions.sparse | The project has no stored sessions or fewer than ten. |
| tokens.attribution | Count the new usage once and preserve the input and output breakdown. | tokens.counting | A usage snapshot repeats and a subsequent model request has a larger cumulative total. |
| tokens.attribution | Pair each result with its call and group adjacent reads without charging the request multiple times. | tokens.calls | A model request reads several files and a tool result arrives separately from its call. |
| tokens.history | Preserve missing values as unknown and show the known observations. | tokens.missing | The selected session has incomplete counters and lacks a historical Git snapshot. |
| cli | Each chart has two points and a gap at the position of the turn with missing usage. | cli.charts | The selected session contains three turns with complete usage for two of them. |
| tokens.subagents | Show the delegation and result in order, preserve the recorded role and ID, and report each thread's counters once under its own scope. | tokens.subagent-usage | A parent spawns a child thread with a recorded role and ID, receives a distinct result and both threads have usage counters. |
| tokens.subagents | Show the delegation with unknown child token counts and keep the parent's observed usage. | tokens.subagent-missing | A parent delegates a task and no child usage is available. |
| files | Report one project-relative row with one read and one edit, using the same selected project sessions as the token report. | files.aggregation | An operation reads the same file twice through different relative spellings and a later operation successfully edits it. |
| files | Keep failed edits out of the edit count, and report the unresolved operation separately without inventing a path. | files.observability | A recorded edit fails and another operation lacks enough information to resolve its target. |
| files | Report 0 for the empty file and null for the deleted file. Use an absolute path and the current size for the outside file if it can be statted. | files.size | An observed file is now empty, another has been deleted and another remains outside the project. |
| commands | Report three execution rows with the correct thread IDs and count the repeated result once. | commands.descendants | A parent and two nested subagents run the same command. One result is recorded twice for the same call. |
| commands | Report truncated as true and retainedPercent as 40. Estimate tokens for the retained output when the tokenizer is available. | commands.retention | Recorded metadata establishes truncation and 400 of 1000 output bytes were retained, excluding the truncation notice. |
| commands | Keep the retained byte count and report truncated as true. Set outputBytes and retainedPercent to null. | commands.unknown | Only shortened model-facing output and a truncation marker are recorded. |
| commands | Report both byte counts as 0 and truncated as false. Set retainedPercent to null because the denominator is zero. | commands.empty | The record confirms a completed command with no output and no truncation. |
| cli | An offset of 0 selects the latest session and -1 selects the previous session. Each successful report contains exactly one session. An omitted offset or an offset of 1 or -3 produces a diagnostic and exits nonzero. | cli.session-number | The project has three sessions ranked by most recent activity. |
| tokens.attribution | Report durationMs as 1500 for the usage row and null for the result row. Preserve the UTC timestamp of each ending event. | tokens.duration | A usage event follows its first associated event by 1500 milliseconds. A separate result event has no duration or matching start. |
| cli | Print human-readable help and exit 0. Token help explains the required offset. | cli.help | Codex is absent and the caller requests root help or tokens --help. |
| cli.audit | Report the detected version and a count of two. Exit 0. | cli.audit-ready | Codex is runnable and the project has two readable eligible sessions. |
| cli.audit | Report the distinct reason and exit 1. Use 0 for a successful lookup with no matches and null when a count cannot be determined. | cli.audit-unavailable | Codex is absent, the history cannot be read, or readable history has no project matches. |

### Command execution report

#### Proposed Command Execution Report Example

```ts
export const commandReport = {
  schemaVersion: 1,
  commands: [
    {
      sessionId: "session-1",
      threadId: "child-thread-1",
      agentRole: "testing",
      command: "go test -v ./...",
      outputBytes: 1000,
      modelOutputBytes: 400,
      modelOutputTokensEstimate: 106,
      tokenizer: "o200k_base",
      truncated: true,
      retainedPercent: 40,
    },
    {
      sessionId: "session-1",
      threadId: "parent-thread-1",
      agentRole: null,
      command: "python3 scripts/check.py",
      outputBytes: null,
      modelOutputBytes: 285,
      modelOutputTokensEstimate: null,
      tokenizer: null,
      truncated: true,
      retainedPercent: null,
    },
  ],
};
```

### Concept registry

#### Concept Registry

| description | id | parent |
| --- | --- | --- |
| Local Codex session discovery and project selection | sessions |  |
| Retrospective token reporting | tokens |  |
| Usage counters and operation grouping | tokens.attribution | tokens |
| Session trends and historical codebase context | tokens.history | tokens |
| Delegated steps and separate child thread usage | tokens.subagents | tokens |
| GitHub CLI extension and its output | cli |  |
| Observed file reads and edits with current file metadata | files |  |
| Recorded shell executions and command output coverage | commands |  |
| Local Codex and project session readiness checks | cli.audit | cli |

### File activity report

#### Proposed File Activity Report Example

```ts
export const fileReport = {
  schemaVersion: 1,
  sessionIds: ["00000000-0000-4000-8000-000000000001"],
  files: [
    { path: "cmd/ludex/main.go", readCount: 2, editCount: 1, sizeBytes: 1840 },
    { path: "testdata/empty.txt", readCount: 1, editCount: 0, sizeBytes: 0 },
    { path: "/tmp/ludex-review.txt", readCount: 1, editCount: 0, sizeBytes: null },
  ],
  unresolvedOperations: [
    {
      sessionId: "00000000-0000-4000-8000-000000000001",
      description: "Recorded shell operation has no reliably identifiable file path",
    },
  ],
  limitations: [
    "Counts cover file activity identifiable in the selected Codex session logs.",
    "File sizes were measured at invocation.",
  ],
}
```

### Token report

#### Proposed Token Report Example

```ts
export const tokenReport = {
  schemaVersion: 1,
  session: {
    id: "session-1",
    createdAt: "2026-01-01T12:00:00Z",
    updatedAt: "2026-01-01T12:02:00Z",
    gitCommit: null,
    rows: [
      {
        threadId: "thread-1",
        agent: "main",
        turn: 1,
        timestamp: "2026-01-01T12:00:30Z",
        durationMs: 12000,
        type: "read",
        description: "Read two project files and delegated the command structure review",
        inputTokens: 1240,
        cachedInputTokens: 800,
        outputTokens: 96,
      },
      {
        threadId: "thread-2",
        agent: "explorer",
        turn: 1,
        timestamp: "2026-01-01T12:01:00Z",
        durationMs: 8500,
        type: "read",
        description: "Reviewed the command definitions",
        inputTokens: 360,
        cachedInputTokens: null,
        outputTokens: 42,
      },
      {
        threadId: "thread-1",
        agent: "main",
        turn: 1,
        timestamp: "2026-01-01T12:02:00Z",
        durationMs: null,
        type: "subagent_result",
        description: "Received the command structure review from explorer",
        inputTokens: null,
        cachedInputTokens: null,
        outputTokens: null,
      },
    ],
  },
};
```

