# gh ludex Design

Current specification for the Codex CLI session telemetry extension.

## Behavior and open questions

### Introduction

#### Scope

`gh ludex` is a GitHub CLI extension for inspecting locally persisted Codex CLI session telemetry. The first command focuses on input and output token use across recent sessions for the current project. The second command reports observed file activity across the same project sessions. The third reports recorded command executions and how much of their output reached the model.

Specification rows distinguish agreed behavior, proposals, observed Codex fields and the chart dependency review. The TypeScript examples illustrate proposed JSON shapes for a Go implementation.

[Codex App Server thread listing](https://learn.chatgpt.com/docs/app-server#list-threads-with-pagination--filters)

### Specification

#### Specification

| concept | description | id | status |
| --- | --- | --- | --- |
| cli | Implement a Go GitHub CLI extension invoked as gh ludex. | cli.extension | agreed |
| cli | Provide three subcommands for token history, file activity and command execution. | cli.commands | agreed |
| cli | Use JSON as the default output for token history. | cli.json | agreed |
| cli | Expose token history as gh ludex tokens with table or chart as explicit alternate formats. | cli.tokens | proposed |
| cli | The token JSON envelope contains schemaVersion and flat sessions, threads, groups and operations arrays. Sessions reference a root thread. Thread rows hold totals and reference their session. Group rows reference a thread and ordered operation rows reference a group. IDs are unique within each array that defines them. Keep token counts as integers or null for unavailable values. Write diagnostics to stderr. | cli.schema | proposed |
| sessions | Identify the latest Codex CLI session in the current project and up to nine preceding sessions. | sessions.project | agreed |
| sessions | Use the canonical nearest Git checkout root at invocation and at the session working directory. Include subdirectories of that checkout and keep linked worktrees, nested repositories and independent clones distinct. | sessions.checkout | proposed |
| sessions | Use local Codex App Server thread/list for discovery. Its cwd filter is exact. Page through eligible sources newest first and filter matches by checkout before applying the limit. Deduplicate by thread ID. | sessions.discovery | proposed |
| sessions | Rank sessions by most recent recorded activity using updatedAt so resumed work can move an existing session forward. Keep ties deterministic by ID and examine all candidates tied at the cutoff. | sessions.recency | proposed |
| sessions | Use the selected thread IDs to read locally persisted Codex JSONL through a version-aware reader. A session with unavailable usage can still appear with unknown counts. | sessions.history | proposed |
| tokens.history | Show input and output token usage over time so users can study changes as the codebase grows. Historical repository size may be unavailable. | tokens.history | agreed |
| tokens.attribution | Provide ordered objects with input and output tokens, a concise human-readable description and an operation type based on Codex JSONL. Condense verbose events into high-level operations such as reads, internal tool calls and writes. | tokens.operations | agreed |
| tokens.attribution | Codex JSONL token_count events expose info.last_token_usage and cumulative info.total_token_usage. Usage includes cached_input_tokens and reasoning_output_tokens where recorded. | tokens.counters | observed |
| tokens.attribution | Codex JSONL uses call_id to correlate tool calls with results and records task boundaries. | tokens.calls | observed |
| tokens.attribution | Attribute token counts once per observed model request group when the evidence supports that boundary. Operation rows describe activity and carry no allocated share of request usage. | tokens.attribution | proposed |
| tokens.attribution | Pair calls and results by call_id within the session. Merge adjacent operations of the same kind within an attributable group. Use deterministic descriptions and preserve ambiguous run_command entries as unknown commands. | tokens.grouping | proposed |
| tokens.subagents | Represent a delegated task as an ordered subagent step with a concise description. Include the child thread ID on the step and the recorded agent role on the linked thread row when available. Include a separate result step when a distinct completion or result is recorded and can be linked to the delegation. | tokens.subagent-step | agreed |
| tokens.subagents | Keep parent request counters and child thread counters separate. Report unknown child counts as null. Store a single usage row per thread and reference the same child thread from its spawn and result rows. Parent totals cover parent usage only. | tokens.subagent-usage | agreed |
| tokens.attribution | Use last_token_usage with the cumulative snapshot to recognize new usage. Deduplicate repeated snapshots. Derive a delta only from comparable, monotonic cumulative counters and keep ambiguous counts unknown. | tokens.dedup | proposed |
| tokens.attribution | Report cached input as a subset of total input and reasoning output as a subset of total output where recorded. Never add these subsets again to the parent counts. | tokens.cached | proposed |
| tokens.history | Show per-turn input and output and session totals separately. Keep a recorded session total when some usage cannot be attributed to groups, and preserve nulls for unknown values. | tokens.totals | proposed |
| tokens.history | Retain the Git commit ID when recorded as evidence for future historical size reconstruction. Historical size is unknown when the relevant snapshot or measurement is unavailable, and current checkout size cannot stand in for it. | tokens.checkout-size | proposed |
| cli | Render separate compact charts for average input and output tokens per turn. Plot one point for each session in oldest-first session order with session ordinal on the horizontal axis. Divide each session total by its recorded turn count when both are complete and the count is positive. Use a gap when the average is unavailable. | cli.chart | proposed |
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
| cli | Each chart has two average points and a gap at the missing session position. | cli.charts | Three selected sessions have complete usage and turn counts for two of them. |
| tokens.subagents | Show the delegation and result in order, preserve the recorded role and ID, and report each thread's counters once under its own scope. | tokens.subagent-usage | A parent spawns a child thread with a recorded role and ID, receives a distinct result and both threads have usage counters. |
| tokens.subagents | Show the delegation with unknown child token counts and keep the parent's observed usage. | tokens.subagent-missing | A parent delegates a task and no child usage is available. |
| files | Report one project-relative row with one read and one edit, using the same selected project sessions as the token report. | files.aggregation | An operation reads the same file twice through different relative spellings and a later operation successfully edits it. |
| files | Keep failed edits out of the edit count, and report the unresolved operation separately without inventing a path. | files.observability | A recorded edit fails and another operation lacks enough information to resolve its target. |
| files | Report 0 for the empty file and null for the deleted file. Use an absolute path and the current size for the outside file if it can be statted. | files.size | An observed file is now empty, another has been deleted and another remains outside the project. |
| commands | Report three execution rows with the correct thread IDs and count the repeated result once. | commands.descendants | A parent and two nested subagents run the same command. One result is recorded twice for the same call. |
| commands | Report truncated as true and retainedPercent as 40. Estimate tokens for the retained output when the tokenizer is available. | commands.retention | Recorded metadata establishes truncation and 400 of 1000 output bytes were retained, excluding the truncation notice. |
| commands | Keep the retained byte count and report truncated as true. Set outputBytes and retainedPercent to null. | commands.unknown | Only shortened model-facing output and a truncation marker are recorded. |
| commands | Report both byte counts as 0 and truncated as false. Set retainedPercent to null because the denominator is zero. | commands.empty | The record confirms a completed command with no output and no truncation. |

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
  sessions: [
    {
      id: "session-1",
      rootThreadId: "thread-1",
      createdAt: "2026-01-01T12:00:00Z",
      updatedAt: "2026-01-01T12:02:00Z",
      gitCommit: null,
    },
  ],
  threads: [
    {
      id: "thread-1",
      sessionId: "session-1",
      parentThreadId: null,
      role: null,
      inputTokens: 1240,
      cachedInputTokens: 800,
      outputTokens: 96,
      reasoningOutputTokens: null,
    },
    {
      id: "thread-2",
      sessionId: "session-1",
      parentThreadId: "thread-1",
      role: "explorer",
      inputTokens: 360,
      cachedInputTokens: null,
      outputTokens: 42,
      reasoningOutputTokens: null,
    },
  ],
  groups: [
    {
      id: "group-1",
      threadId: "thread-1",
      turn: 1,
      inputTokens: 1240,
      cachedInputTokens: 800,
      outputTokens: 96,
      reasoningOutputTokens: null,
    },
  ],
  operations: [
    {
      groupId: "group-1",
      type: "read",
      description: "Read two project files",
    },
    {
      groupId: "group-1",
      type: "subagent",
      description: "Delegated the command structure review",
      childThreadId: "thread-2",
    },
    {
      groupId: "group-1",
      type: "subagent_result",
      description: "Received the command structure review",
      childThreadId: "thread-2",
    },
  ],
};
```

