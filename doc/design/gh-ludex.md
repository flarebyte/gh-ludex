# gh ludex Design

Current specification for the Codex CLI session telemetry extension.

## Behavior and responsibilities

### Functional responsibilities

#### Functional Responsibilities

| boundary | concept | data_and_state_ownership | dependencies | expected_behavior | id | inputs | outputs | purpose_and_scope | rules_and_invariants | spec_refs |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Owns argument validity. Session availability is decided by session-selection. | cli | Command names, flag contract and help text. | Pass valid offsets to session-selection and format choices to report-output. | Recognize reports and audit, validate arguments, and produce help and argument errors. | cli-invocation | Command name, arguments and flags. | Validated invocation or help or argument error. | Define the public command interface. | Reports require offsets 0 through -9. Help succeeds without Codex or history. | cli.extension cli.commands cli.tokens cli.help cli.session cli.audit |
| Does not resolve paths of individual file operations or rank sessions. | sessions | Canonical project identity for this invocation. | Used by session-selection, session-metadata and file-activity. | Resolve the canonical checkout for the invocation and determine whether candidate session directories belong to it. | project-scope | Invocation directory, candidate working directory and checkout evidence. | Project root and candidate membership or indeterminate scope. | Establish which local checkout is the current project. | Ordinary subdirectories qualify. Other worktrees, clones and nested repositories stay distinct under the proposed rule. Outside Git, match the exact invocation directory. | sessions.project sessions.checkout |
| Does not classify events, probe Codex version or construct report metadata. | sessions | Ordered candidate window and offset mapping. | Depends on project-scope. Supplies audit and recorded-evidence. | Discover eligible roots, filter by project, deduplicate, rank and resolve one offset. | session-selection | Project scope, local discovery records, eligibility rules and optional report offset. | Recent candidate window, selected root session or unavailable selection. | Identify and select recent project sessions. | Apply scope and eligibility before the ten-session cap. Rank by recorded activity with deterministic ties. A descendant does not consume another root offset. Ignore archived sessions and keep unreadable indexed roots in their original positions. | sessions.project sessions.discovery sessions.recency cli.session |
| Does not infer historical repository size or row-level timing. | sessions | Report-visible session metadata and elapsed span. | Consumes session-selection, project-scope and recorded-evidence as needed. Supplies report-output. | Expose session identity, checkout root, timestamps, elapsed span and recorded commit. | session-metadata | Selected root identity, session metadata evidence and project root. | One shared session descriptor. | Describe the same selected session consistently across reports. | Use UTC, null for missing metadata or invalid spans, and include idle time in durationMs. | sessions.metadata |
| Does not attribute usage, infer file effects or measure output retention. | sessions | Event provenance, correlation and evidence availability; Codex owns stored history. | Consumes session-selection. Supplies token-usage, token-timeline, file-activity, command-executions and audit. | Read known event layouts, associate descendant threads and correlate tool calls and results by thread and call ID when supported. | recorded-evidence | Candidate or selected root thread, current or recent local history and recorded event identifiers. | Thread lineage, normalized observations, correlated events and coverage and readability information. | Make stored Codex evidence available with its scope and coverage. | Preserve thread identity and chronology. Keep distinct calls distinct. Expose missing or ambiguous evidence. Skip corrupt or unsupported records and expose partial coverage. | sessions.history tokens.calls tokens.grouping commands.scope commands.entries commands.coverage |
| Does not estimate tokens for individual command output or assign usage to individual file operations. | tokens.attribution | Counter interpretation and accounting scope. | Consumes recorded-evidence. Supplies token-timeline and token presentation. | Interpret snapshots, deduplicate counts, attribute usage when boundaries are supported and supply fallback totals. | token-usage | Usage records, thread scope and request or turn evidence. | Usage counts by request or thread and coverage state. | Account for model request and thread token usage. | Keep cached input and reasoning output within their parent counts. Use comparable monotonic deltas. Flag invalid subsets and retain the parent count. Use a thread total only when no request usage can be attributed. | tokens.counters tokens.attribution tokens.subagent-usage tokens.dedup tokens.cached tokens.totals |
| Does not reinterpret counters or use session duration as an activity duration. | tokens | Descriptions, operation labels and row timing. | Depends on recorded-evidence and token-usage. Supplies report-output. | Summarize associated operations, label executing agents, show delegation and results, and attach timestamps and durations where supported. | token-timeline | Correlated events, thread identities and accounted usage. | Ordered activity rows and turn summaries where supported. | Explain activity and usage in chronological rows. | Use main for the root. Preserve unknown numbers as null. Keep thread IDs even when labels match. Activity intervals may overlap. | tokens.history tokens.operations tokens.attribution tokens.grouping tokens.subagent-step tokens.subagent-usage tokens.totals tokens.duration cli.schema |
| Does not infer unrecorded accesses or measure file size. | files | Normalized file identity and access counts. | Depends on project-scope and recorded-evidence. Supplies paths to file-size. | Resolve paths against operation context, count observed reads and successful edits, and surface unresolved activity. Include recorded descendant activity. | file-activity | Recorded operations, effective working directories and project root. | Per-file counts and unresolved operations. | Summarize identifiable file access in the selected session. | Count a file once per category per operation. Use project-relative paths inside the root and absolute paths outside. Exclude failed edits and unresolved paths from counts. | files.command files.counts files.paths files.observability |
| Does not open files for access attribution or reconstruct historical sizes. | files | Current size observation only. | Depends on file-activity for resolved paths. | Look up byte size at report invocation. | file-size | Resolved path and current filesystem metadata. | Size in bytes or null for each observed file. | Annotate observed files with current size. | Use zero for an empty regular file. Use null if missing, nonregular or unavailable. | files.size |
| Does not run commands, infer file effects or compute token usage. | commands | Execution list and provenance. | Consumes recorded-evidence. Supplies command-output. | Emit one entry per root or recorded descendant execution and retain recorded labels, command text and outcome. | command-executions | Correlated execution events and thread lineage. | Execution identity, recorded attributes and associated output evidence. | Identify recorded shell and script executions. | Keep repeated executions with distinct identities. Missing output does not erase a known execution. | commands.scope commands.entries commands.coverage |
| Does not treat estimated output tokens as recorded model usage. | commands | Output measurements and their evidence status. | Consumes command-executions. | Measure known byte counts, detect truncation when supported, calculate retention and estimate tokens where possible. | command-output | Captured and retained output evidence and truncation markers. | Byte counts, truncation state, retention percentage and rough captured token estimate. | Measure captured and retained command output. | Use UTF-8 bytes and exclude tool framing. Keep known zero distinct from unknown. A missing or zero denominator yields null retention. Do not reconstruct omitted output. | commands.bytes commands.tokens commands.truncation commands.coverage |
| Does not select sessions, infer event meaning or calculate new measurements. | cli | Public field names, version and presentation semantics. | Consumes session-metadata and report results and current-codebase-size for token reports. Chart depends on turn summaries. | Combine shared metadata and report-specific results and render JSON or supported alternate formats. | report-output | Session descriptor, report results, diagnostics and format choice. | Versioned report and diagnostics. | Present one selected session in the requested report format. | Expose one session object and top-level result lists. Keep JSON stdout machine-readable and show data warnings within it. Chart gaps reflect missing turn data. Flatten turns across threads in recorded chronological order. | cli.json cli.schema cli.chart cli.chart-dependency files.command commands.scope sessions.metadata cli.partial-data |
| Does not choose a report offset or produce report rows. | cli.audit | Readiness results and status for the current invocation. | Consumes project-scope, session-selection and recorded-evidence. Uses the CLI output contract for JSON and diagnostics. | Check whether Codex runs and whether eligible session history can be read. Report distinct failures and readiness status. | audit-readiness | Local Codex runtime and shared project selection and readability evidence. | Structured check results, version when known, readable count or null, and exit status. | Assess whether local reporting is ready for the project. | Use the same eligibility rules as reports. Distinguish zero matches from unknown. No model session, login request or history changes. | cli.audit cli.audit-output cli.audit-exit |
| Does not compute sizes from session commits or individual file access counts. | tokens.history | Invocation-time aggregate checkout size. | Depends on project-scope. Supplies report-output. | Sum current bytes of existing tracked regular files. | current-codebase-size | Project root, Git tracked paths and current filesystem metadata. | Current byte total or null. | Measure the current checked-out codebase for token reports. | Exclude untracked and deleted paths, symlinks and submodule contents. Return null if there is no Git checkout or a reliable total cannot be measured. | tokens.checkout-size |

### Introduction

#### Scope

`gh ludex` is a GitHub CLI extension for inspecting locally persisted Codex CLI session telemetry. The first command reports input and output token use for one selected recent project session. The second reports observed file activity. The third reports recorded command executions and how much of their output reached the model. Each report covers one selected recent project session. The audit command checks local Codex and project session availability. Reports preserve usable observations and show warnings in their output when history is incomplete.

Specification rows distinguish agreed behavior, proposals, observed Codex fields and the chart dependency review. The TypeScript examples illustrate proposed JSON shapes for a Go implementation.

[Codex App Server thread listing](https://learn.chatgpt.com/docs/app-server#list-threads-with-pagination--filters)

### Responsibility analysis

#### Overlaps, Dependencies and Gaps

| concept | finding | id | kind | responsibilities |
| --- | --- | --- | --- | --- |
| sessions | Audit and reports need identical project and eligibility decisions. Audit evaluates readability across the window while reports select one offset. | shared-selection | overlap | session-selection audit-readiness |
| sessions | All three reports can consume the same call and result. Correlation and provenance are shared. A narrative summary, file effect and execution entry are distinct interpretations. | shared-evidence | overlap | recorded-evidence token-timeline file-activity command-executions |
| tokens.attribution | Recorded model usage and estimated tokens for retained command output have different scope. Adding the estimate to recorded usage would double count or mix measurements. | token-measures | overlap | token-usage command-output |
| tokens.attribution | Session span includes idle time. Row timing depends on associated events and can overlap across agents. Summing rows cannot establish session duration. | timing | overlap | session-metadata token-timeline |
| sessions | Audit counts readable logs separately from indexed matches. Reports keep the original offset and return partial results with warnings if the selected evidence is unreadable. | discovery-readability | implicit-dependency | session-selection recorded-evidence audit-readiness |
| files | Path identity uses recorded paths and lexical normalization. Aliases through symlinks or case differences can remain distinct. | file-identities | boundary | file-activity file-size |
| tokens.attribution | Use recorded evidence for request grouping. Unclear group boundaries leave activity visible with unknown usage. Counter resets establish a new baseline. | request-evidence | boundary | recorded-evidence token-usage token-timeline |
| commands | Measure full and retained content only when separately established. The rough token estimate requires captured command output. Conflicting sizes leave retention unknown. | truncation-evidence | boundary | command-executions command-output |
| sessions | Index-only discovery can miss unindexed history. A failed lookup can report index coverage limits, but cannot identify a specific unseen session. | history-coverage | implicit-dependency | session-selection recorded-evidence audit-readiness |
| sessions | Moved or deleted historical directories can make project membership indeterminate. Keep the observation unknown when checkout evidence is insufficient. | historical-paths | gap | project-scope session-selection file-activity |

### Specification

#### Specification

| concept | description | id | status |
| --- | --- | --- | --- |
| cli | Implement a Go GitHub CLI extension invoked as gh ludex. | cli.extension | agreed |
| cli | Provide three report subcommands for token history, file activity and command execution, plus an audit command. | cli.commands | agreed |
| cli | Use JSON as the default output for token history. | cli.json | agreed |
| cli | Run gh ludex tokens to report token activity for one project session. | cli.tokens | agreed |
| cli | All three report commands accept an optional --session <number>. The default is 0 for the latest root session. Use -1 for the previous one, down to -9. Invalid arguments produce a stderr diagnostic. An unavailable offset produces the session discovery error. Both exit nonzero. | cli.session | agreed |
| cli | The token JSON envelope contains schemaVersion, one session object with shared session metadata and a separate top-level rows array with chronological activity followed by any untimed session totals. Each row includes executing thread ID, agent, agentRole, turn, timestamp, durationMs, a high-level type, a concise description and token counts. Keep token counts as integers or null for unavailable values. Write argument errors and operational diagnostics to stderr. Include data coverage warnings and structured session discovery failures in stdout as specified. | cli.schema | proposed |
| sessions | Identify up to ten eligible interactive root Codex sessions in the current project. Descendant threads belong to their root session and do not occupy their own offsets. | sessions.project | agreed |
| sessions | Use the canonical nearest Git checkout root as the project boundary. Ordinary subdirectories qualify and separate worktrees, clones and nested repositories stay distinct. Outside Git, use the canonical invocation directory and require an exact match with the recorded session working directory. | sessions.checkout | agreed |
| sessions | Use local Codex App Server thread/list for discovery. Its cwd filter is exact. Page through eligible sources newest first and filter matches by checkout before applying the limit. Deduplicate by thread ID. For audit and reports alike, use useStateDbOnly=true so listing does not trigger metadata repair. Index-only discovery can miss unindexed sessions. A listing entry alone does not prove that its log is readable. Ignore archived sessions. Discover interactive roots with source kinds cli and vscode and include recorded scripted activity when it is part of a selected session or its recorded descendant history. A standalone codex exec run does not receive its own offset. If discovery cannot supply the requested offset, return a versioned JSON error on stdout and exit nonzero. Distinguish discovery failure from a completed lookup with no session at the requested offset. If lookup fails after connecting to the App Server, use the remaining discovery time to identify other indexed source kinds in the checkout and include any found in the error message. Do not scan unindexed logs as a fallback. | sessions.discovery | proposed |
| sessions | Rank sessions by most recent recorded activity using updatedAt so resumed work can move an existing session forward. Order tied activity timestamps by ascending session ID and examine all candidates tied at the cutoff. | sessions.recency | proposed |
| sessions | Support the current and recent Codex event layouts on a best-effort basis. Read recognized records and skip corrupt or unsupported records while preserving usable observations. Keep indexed sessions in offset order even when their logs cannot be read. | sessions.history | agreed |
| tokens.history | Show input and output token usage over time within the selected session and report the current checkout size separately. | tokens.history | agreed |
| tokens.attribution | Provide ordered rows with input and output tokens, a concise human-readable description and a high-level type based on Codex JSONL. Summarize related actions in the description, such as reading source, calling a tool or editing a file. | tokens.operations | agreed |
| tokens.attribution | Codex JSONL token_count events expose info.last_token_usage and cumulative info.total_token_usage. Usage includes cached_input_tokens and reasoning_output_tokens where recorded. | tokens.counters | observed |
| tokens.attribution | Codex JSONL uses call_id to correlate tool calls with results and records task boundaries. | tokens.calls | observed |
| tokens.attribution | Emit usage once per model request when supported by recorded evidence. Summarize associated operations in the row description. Keep significant activity with null usage when a request cannot be identified. | tokens.attribution | proposed |
| tokens.attribution | Pair calls and results by call_id within the executing thread. Merge adjacent operations of the same kind within an attributable group. Use deterministic descriptions and preserve ambiguous run_command entries as unknown commands. | tokens.grouping | proposed |
| tokens.subagents | Label each row with the executing agent. Use main for the root thread, the recorded agent name or role for a child and subagent if neither was recorded. In JSON, expose the recorded role as agentRole or null when unavailable. In tables, prefer the recorded role in the thread legend and fall back to the agent label. Describe delegations and distinct results in timeline order when observed. | tokens.subagent-step | agreed |
| tokens.subagents | Use the executing thread ID to keep usage distinct when agents share a name. Report each request once under the agent that ran it. Preserve unknown child usage as null when only the delegation is known and exclude child usage from parent totals. | tokens.subagent-usage | agreed |
| tokens.attribution | Use cumulative snapshots to detect repeated usage within the executing thread. Derive deltas only between comparable snapshots whose counters did not decrease. After a reset, treat the new snapshot as a baseline. Leave ambiguous usage unknown. | tokens.dedup | proposed |
| tokens.attribution | Report cached input as a subset of total input and reasoning output as a subset of total output where recorded. Never add these subsets again to the parent counts. If a subset exceeds its comparable parent count, preserve the parent count, report the subset as null and emit a diagnostic. | tokens.cached | proposed |
| tokens.history | Keep attributable request counts even when some usage is missing. Use one recorded session_total row for a thread only when no request counts can be attributed to it. This row has null turn, timestamp and durationMs and follows activity rows. Never report detailed counts and a full total for the same thread. | tokens.totals | proposed |
| tokens.history | Set top-level currentCodebaseSizeBytes in the token report to the sum of current byte sizes of existing Git-tracked regular files in the selected project checkout. Exclude untracked files, deleted paths, symlinks and submodule contents. Use zero for an empty measured checkout and null if there is no Git checkout or a reliable total is unavailable. Retain the recorded session commit when available. No historical size calculation is required. | tokens.checkout-size | agreed |
| cli | For tokens, offer --format json (default), --format table and --format chart for the selected session. Plot separate compact input and output charts in turn order. Use a gap when a turn total is unavailable. Exclude session_total rows from turn points. Flatten root and descendant turns into one chronological series. Treat each executing thread and local turn pair as distinct, and label by agent and turn. When the role is recorded, use agent / agentRole for the chart label. Use recorded turn start or the first timed row as the sort timestamp, then thread ID and local turn as tie-breakers. Do not align turns by their numbers across threads. | cli.chart | proposed |
| cli | Go asciigraph v0.10.0 received a PASS in a direct-only Pulse review with zero advisories and flags and no dependencies. It is a candidate for terminal charting. | cli.chart-dependency | reviewed |
| files | Run gh ludex files to report file activity for one selected project session. Use JSON by default. With --format chart plot read and edit counts by path on separate scales and show counts for unresolved operations. Include observed accesses by recorded descendants. | files.command | agreed |
| files | Aggregate observed reads and successful edits by normalized file path. Count at most once per file and category within an operation. | files.counts | agreed |
| files | Resolve relative paths against the recorded operation working directory when available. Normalize dot segments without following symlinks or folding case for path identity. Show paths within the project root as relative and other paths as absolute. Leave unresolved paths out of per-file counts. | files.paths | agreed |
| files | Group unresolved operations by description and report the count for each description. Describe the limits of the recorded evidence. Leave unattributed activity out of per-file counts, and exclude failed edits from edit counts. | files.observability | agreed |
| files | Report sizeBytes as the byte size of the current regular file when it can be obtained at invocation. An empty file has size 0. Use null if the file is missing, is not regular or its size cannot be obtained. The size describes the file at invocation. | files.size | agreed |
| commands | Run gh ludex commands to report executions for one selected project session. Include executions from its recorded descendant threads when available. Use JSON by default. | commands.scope | agreed |
| commands | Emit one row per recorded shell or script execution, including its recorded command text and executing thread ID. Include agent role, working directory and outcome when recorded. Include commandNames as a best-effort list of unique command labels in first-seen order. Skip here-document bodies. Keep up to three consecutive subcommand-like words after the executable and stop at flags or path-like arguments. Keep only the executable for common commands that take operands. The labels describe recorded syntax and may include commands skipped at runtime. Include filePaths as a sorted list of distinct path candidates from the recorded shell words and redirections. Candidates need no matching file on disk and do not establish file access. With --format chart rank command names and file paths and URLs by command row count. For chart URLs keep only the scheme and host and path and count each resulting label once per row. Sort counts descending and break ties alphabetically. Apply --limit n to each category after counting the session and show all entries when n is zero or omitted. Include urls as a separate sorted list of distinct HTTP and HTTPS URL candidates from the recorded command including inline Python code passed through -c or a here-document. Preserve repeated executions and pair calls with results by ID within each thread. | commands.entries | agreed |
| commands | Use recorded evidence of the complete output for outputBytes and the actual model-facing result for modelOutputBytes. Count UTF-8 bytes of the output text when available, excluding tool framing and truncation notices. Leave a measurement null when the evidence does not establish it. | commands.bytes | agreed |
| commands | In command report schema version 2 report capturedOutputTokensEstimate from the output saved by Codex. Count runs of letters or digits and individual punctuation or symbols. Ignore whitespace and Codex persistence truncation markers. Use null when a reliable capture is unavailable. | commands.tokens | agreed |
| commands | Report truncated as true or false when the record establishes whether output was omitted, and null when evidence is insufficient. Calculate retainedPercent as 100 times modelOutputBytes divided by outputBytes when both are known and outputBytes is positive and at least as large as modelOutputBytes. Use null otherwise. Report null and emit a diagnostic for conflicting measurements. | commands.truncation | agreed |
| commands | Keep known fields when output or descendant history is missing. Preserve zero for known empty output, use null for unavailable measurements and never reconstruct omitted output from a truncation marker. | commands.coverage | agreed |
| tokens.attribution | Keep timestamp as the UTC time of the usage event or activity record. For a usage row, durationMs is elapsed wall-clock time from the first reliably associated event to the usage event. For an activity-only row, use the recorded duration or a matched start and end. Use null when the interval cannot be established or the row is a session total. Durations can overlap across agents. | tokens.duration | proposed |
| cli | Support gh ludex --help and --help on tokens, files, commands and audit. Show purpose, usage, arguments, flags, defaults and examples as applicable. Report command help explains the default session offset and shows how to select the previous session. Help exits successfully without needing Codex or session data. | cli.help | agreed |
| cli.audit | Provide gh ludex audit to check whether Codex is on PATH and runnable and whether readable Codex sessions are available for the current project. Use the report commands’ project matching and session eligibility rules. | cli.audit | agreed |
| cli.audit | Emit JSON by default with schemaVersion, a Codex check that includes the version when available, and a project session check with matchingSessionCount and readableSessionCount for the recent window. Distinguish a missing CLI, a failed version check, unavailable history and no matching sessions. If discovery succeeds, a window with matches but no readable logs has a positive matching count and a readable count of zero. Use null when a count cannot be determined. Include warnings on stdout when session evidence is incomplete or corrupt. | cli.audit-output | proposed |
| cli.audit | Exit 0 when Codex is runnable and at least one readable eligible session is found. For a valid audit invocation, exit 1 when readiness cannot be confirmed and still emit the structured results. Inspect local data without starting a model session, changing stored history or requesting login. | cli.audit-exit | proposed |
| sessions | Include one session object in each tokens, files and commands JSON report. Use the same id, createdAt, updatedAt, durationMs, projectRoot and gitCommit metadata fields in each. Timestamps are RFC 3339 UTC strings. Session durationMs is the elapsed span from createdAt to updatedAt, including idle time between recorded activity. Use null for duration when timestamps are missing or inconsistent. Use null for unavailable timestamps or commit. projectRoot is the absolute canonical local project directory used for session selection and project-relative paths. Report rows inherit the scope of that session. | sessions.metadata | proposed |
| cli | Use best-effort reporting. Keep known values, use null for unknown measurements and reserve zero for measured zero. On a valid selection, emit a report even if all rows are unavailable. Report missing or skipped evidence in a top-level warnings array on JSON stdout and in a visible note in table or chart output. An empty results array accompanied by a coverage warning represents missing evidence. Optional unavailable values do not each require a warning. | cli.partial-data | agreed |
| document-audit | Record one row per successfully committed document create, update or delete to show how documents change over time. Skip failed operations and no-op updates. Record the full Corkboard principal resolved from --as (for example human:owner or agent:testing) and the document UUID as id. Capture name, format, schemaId, scope and status after create or update and immediately before delete. | document-audit.events | proposed |
| document-audit | Maintain one audit log per Corkboard Git worktree at .gh-corkboard/audit.csv relative to the worktree root. Covered document changes append to that UTF-8 comma-delimited file. Use the existing /.gh-corkboard/ ignore rule. Create it on the first recorded change and write the header once in this exact order: changed_at,principal,action,id,name,format,schemaId,scope,status,previous_status,changed_fields,characters_changed. Use standard CSV quoting, including for commas, quotes and newlines in values. Write changed_at as an RFC 3339 UTC timestamp and action as create, update or delete. Leave an unavailable optional value empty. | document-audit.csv | proposed |
| document-audit | Store status in its own column. Use the Corkboard document index field names and values for id, name, format, schemaId, scope and status. Format values include csv and md. Leave schemaId empty when the document has no schema. Use the full scope value such as topic:testing so the topic is visible for topic-scoped documents. On an update that changes status, put the old value in previous_status when available. On update, encode changed_fields as a JSON array of changed metadata field names as spelled by Corkboard, including status when it changes. Use [] for a body-only update and leave changed_fields empty on create and delete. | document-audit.metadata | proposed |
| document-audit | Count inserted plus removed Unicode code points in the document body using a shortest insertion-and-deletion diff. On create count all inserted code points and on delete count all removed code points. Use 0 for a metadata-only update and an empty cell when the count cannot be determined. Persist the count alone, omitting the body and diff text. | document-audit.characters | proposed |
| document-audit | Run gh ludex audit log to read .gh-corkboard/audit.csv relative to the current Git worktree root. Treat audit as a command group with log as its document history subcommand. Preserve the existing readiness check when audit is invoked without a subcommand. List log in audit --help. Require a Git worktree when reading the log. The command takes no positional arguments. Accept --format table or --format csv, defaulting to table. Table output goes to stdout in descending timestamp order, preserving source row order for equal timestamps. Display status as old → new when previous_status is present, render changed fields as a readable list, display format and scope, and show a dash for unavailable character counts. Escape embedded line breaks and terminal control characters in table cells. CSV mode writes the validated CSV to stdout in its original order. | document-audit.command | proposed |
| document-audit | A missing .gh-corkboard/audit.csv in a resolved worktree and a valid header-only file both represent an empty history. Print the table headers or CSV header and exit successfully. An unresolved Git worktree root produces a stderr diagnostic and a nonzero exit. Invalid arguments, unreadable files, unexpected headers and malformed rows produce a stderr diagnostic and a nonzero exit with no report on stdout. The command --help succeeds without a project or CSV. Reading the file requires neither Codex nor session discovery. | document-audit.errors | proposed |
| document-audit | Cover document changes made through Corkboard create, update, patch and delete. Record patch as update. Compare persisted metadata and formatted body values to skip no-op updates. Direct file edits and index maintenance are outside this event set. | document-audit.coverage | proposed |
| document-audit | Serialize audit creation and append under the exclusive Corkboard board lock. Append only after the document operation and catalog save succeed. If append fails, report that the document change was saved and its audit row could not be recorded. Preserve the saved change and make the failure visible without suggesting that the mutation should be retried. The CSV is a best-effort change history and a crash between commit and append can leave a gap. | document-audit.append | proposed |
| document-audit | Read a consistent CSV snapshot under the shared Corkboard board lock when a board exists. Hold the lock through the file read and release it before formatting output. For a Git worktree with neither a board nor an audit CSV, show empty history. If a CSV exists but the shared lock is unavailable, report an error. | document-audit.snapshot | proposed |
| document-audit | Measure stored formatted body text. On delete, read the existing body before removing it when feasible. Bound the work needed to compute the exact count and leave the count empty if the body is unavailable or the computation exceeds its budget. A skipped count does not prevent the change or its audit row. | document-audit.count-limits | proposed |

## Verification and examples

### Acceptance scenarios

#### Acceptance Scenarios

| concept | expected | id | scenario |
| --- | --- | --- | --- |
| sessions | Only sessions in the current checkout qualify, including ordinary child paths. | sessions.isolation | History contains sessions in the checkout root, child paths, a nested repository and an unrelated checkout. |
| sessions | Continue paging until the latest ten unique matches are known or eligible history is exhausted. | sessions.pagination | The newest page contains fewer than ten matching sessions but later pages contain more. |
| sessions | The older session moves ahead and appears once. | sessions.recency | An older session is resumed and its recorded activity later exceeds a newer session's timestamp. |
| sessions | Discovery returns only available matches. A report requested for an unavailable offset fails without producing a report. | sessions.sparse | The project has no stored sessions or fewer than ten. |
| tokens.attribution | Count the new usage once and preserve the input and output breakdown. | tokens.counting | A usage snapshot repeats and a subsequent model request has a larger cumulative total. |
| tokens.attribution | Pair each result with its call and group adjacent reads without charging the request multiple times. | tokens.calls | A model request reads several files and a tool result arrives separately from its call. |
| tokens.history | Preserve missing values as unknown and show the known observations. | tokens.missing | The selected session has incomplete counters and lacks a historical Git snapshot. |
| cli | Each chart has two points and a gap at the position of the turn with missing usage. | cli.charts | The selected session contains three turns with complete usage for two of them. |
| tokens.subagents | Show the delegation and result in order, preserve the recorded role and ID, and report each thread's counters once under its own scope. | tokens.subagent-usage | A parent spawns a child thread with a recorded role and ID, receives a distinct result and both threads have usage counters. |
| tokens.subagents | Show the delegation and keep the parent's observed usage. Any row representing the child without a usage record has null counts. | tokens.subagent-missing | A parent delegates a task and no child usage is available. |
| files | Report one project-relative row with one read and one edit for the selected session. | files.aggregation | An operation reads the same file twice through different relative spellings and a later operation successfully edits it. |
| files | Keep failed edits out of the edit count, and report the unresolved operation separately without inventing a path. | files.observability | A recorded edit fails and another operation lacks enough information to resolve its target. |
| files | Report 0 for the empty file and null for the deleted file. Use an absolute path and the current size for the outside file if it can be statted. | files.size | An observed file is now empty, another has been deleted and another remains outside the project. |
| commands | Report three execution rows with the correct thread IDs and count the repeated result once. | commands.descendants | A parent and two nested subagents run the same command. One result is recorded twice for the same call. |
| commands | Report truncated as true and retainedPercent as 40. Estimate tokens separately from the saved command capture when available. | commands.retention | Recorded metadata establishes truncation and 400 of 1000 output bytes were retained, excluding the truncation notice. |
| commands | Keep the retained byte count and report truncated as true. Set outputBytes and retainedPercent to null. | commands.unknown | Only shortened model-facing output and a truncation marker are recorded. |
| commands | Report both byte counts as 0 and truncated as false. Set retainedPercent to null because the denominator is zero. | commands.empty | The record confirms a completed command with no output and no truncation. |
| cli | For each report command, offset 0 selects the latest session and -1 selects the previous session. Each successful report contains exactly one session. An omitted offset or an offset of 1 or -3 produces a diagnostic and exits nonzero. | cli.session-number | The project has three sessions ranked by most recent activity. |
| tokens.attribution | Report durationMs as 1500 for the usage row and null for the result row. Preserve the UTC timestamp of each ending event. | tokens.duration | A usage event follows its first associated event by 1500 milliseconds. A separate result event has no duration or matching start. |
| cli | Print human-readable help and exit 0. Help for all three reports explains the required offset. | cli.help | Codex is absent and the caller requests root or subcommand help. |
| cli.audit | Report the detected version and matching and readable counts of two. Exit 0. | cli.audit-ready | Codex is runnable and the project has two readable eligible sessions. |
| cli.audit | Report the distinct reason and exit 1. Use two zero counts for a successful lookup with no matches and null for any count that cannot be determined. | cli.audit-unavailable | Codex is absent, the history cannot be read, or readable history has no project matches. |
| sessions | All three reports contain one session object with identical metadata field names and values. Report rows need no repeated session ID. | sessions.metadata | The same session is selected in all three report commands. |
| sessions | Report the absolute checkout root and durationMs of 120000. If either timestamp is unavailable or the update predates creation, report a null duration. | sessions.metadata-duration | A report runs from a checkout subdirectory and selects a session with creation and update timestamps two minutes apart. |
| tokens.attribution | Keep the input count, report cached input as null and emit a diagnostic. | tokens.invalid-subset | A cached input count exceeds the comparable input count. |
| tokens.history | Emit an untimed session_total row only for the thread without attributable request usage. Keep the other thread’s known request counts and warn if its usage coverage is incomplete. | tokens.fallback-total | One thread has only a recorded total and another has partial request attribution. |
| sessions | Audit and reports use the same read-only discovery window. Audit does not count the unreadable rollout as readable. | sessions.read-only-discovery | A session is listed in the Codex index but its rollout cannot be read. |
| cli.audit | Report a version-check failure distinct from a missing executable and exit 1. | cli.audit-version | Codex is on PATH but its version probe fails. |
| commands | Leave retainedPercent null and emit a diagnostic. | commands.inconsistent-bytes | Recorded retained bytes exceed the recorded full size. |
| cli.audit | Report three matching and one readable session. If Codex is runnable, exit 0. | cli.audit-partial | Discovery finds three matching sessions and one of their logs is readable. |
| sessions | The active cli and vscode roots share the offset window. An unavailable offset error mentions exec when the scripted root is found in the checkout. | sessions.source-window | Discovery sees an archived root, a standalone scripted root and active cli and vscode roots. |
| sessions | Only the exact recorded working directory matches. | sessions.non-git | The invocation is outside Git and history contains its directory plus a child directory. |
| sessions | Offset 0 returns the latest metadata with empty results and a stdout warning. Offset -1 still selects the previous root. | sessions.unreadable | The latest matching indexed root is unreadable and the previous root is readable. |
| sessions | Keep results from valid events and report the skipped evidence in the JSON warnings array. | sessions.partial | A rollout contains a damaged line between valid events. |
| sessions | Return a clear JSON error on stdout and exit nonzero without scanning for missing logs. | sessions.index-miss | The requested offset is absent from the Codex index. |
| files | Count both observations under the same normalized path. | files.descendants | A recorded child thread reads a file and its root edits that file. |
| tokens.history | Place both in the flattened chronological chart and keep their counts separate. | tokens.flat-turns | A root and child both have a local turn 1 with distinct recorded start times. |
| tokens.history | Report currentCodebaseSizeBytes as 300. The recorded session commit remains independent of the measurement. | tokens.current-size | A historical session is selected. The checkout now has two tracked regular files totaling 300 bytes, plus an untracked file and a tracked symlink. |
| tokens.history | Return the token report with currentCodebaseSizeBytes set to null. | tokens.current-size-unavailable | The exact-directory project is outside Git or the current checkout size cannot be measured reliably. |
| document-audit | Record three rows with the same document UUID and each caller’s full principal. Put the old status on the update and use the final name, format, schemaId, scope and status on deletion. | document-audit.lifecycle | A human creates a document and changes its status, then an agent deletes it. |
| document-audit | Store 6, 0 and an empty character-count cell respectively. Omit the document body. | document-audit.counts | A body changes from cat to dog, followed by a status-only change and an event with unavailable body evidence. |
| document-audit | Parse the quoted fields and render the table newest first with stable ties. CSV mode preserves file order. | document-audit.display | A CSV contains quoted metadata and rows with timestamps out of order or tied. |
| document-audit | Missing and header-only logs succeed with empty output rows. The malformed row produces a diagnostic and nonzero exit without partial stdout. | document-audit.invalid | The project audit CSV is missing or header-only or contains a malformed row. |
| document-audit | Both invocations use the same worktree-relative .gh-corkboard/audit.csv without a filename argument. | document-audit.project-log | The audit log subcommand runs from the project root and a nested directory. |
| document-audit | Show the full scope value in CSV and table output for both actions. | document-audit.topic | One action affects a document in topic:testing and another affects a document in agent:testing. |
| document-audit | Record one update row for the patch. The no-op update and the direct edit produce no rows. | document-audit.coverage | A patch changes the stored body, an update leaves it unchanged, and someone edits a file directly. |
| document-audit | Preserve the document change and report explicitly that its audit row could not be recorded. | document-audit.append-failure | The document and catalog save succeed but the CSV append fails. |
| document-audit | Read under the shared lock and display only complete CSV rows. | document-audit.snapshot | Ludex opens the audit log while Corkboard is appending a row. |
| document-audit | Use one .gh-corkboard/audit.csv per worktree. Outside Git return a diagnostic and exit nonzero. | document-audit.worktree | Two Git worktrees have separate Corkboard boards and the command also runs outside Git. |
| document-audit | Save the document and record its audit event with an empty character count. | document-audit.count-budget | A body comparison exceeds the character-count computation budget. |

### CLI command and flag examples

#### CLI Command and Flag Examples

| concept | expected_result | flag_behavior | id | invocation | spec_refs | spec_status |
| --- | --- | --- | --- | --- | --- | --- |
| cli | Show available subcommands and usage. Exit 0 without Codex or session data. | --help takes no value. | root-help | gh ludex --help | cli.help | agreed |
| tokens | Show token activity for the latest project session as JSON. | Reports default to offset 0. Valid offsets are 0 through -9 when available. | tokens-latest | gh ludex tokens | cli.session cli.tokens cli.json | agreed |
| tokens | Show the previous session as a terminal table. | --format is optional for tokens. Proposed values are json (default), table and chart. | tokens-table | gh ludex tokens --session -1 --format table | cli.session cli.tokens cli.chart | proposed |
| tokens | Show input and output tokens by turn for the latest session. | --format chart selects the token chart. | tokens-chart | gh ludex tokens --format chart | cli.session cli.tokens cli.chart | proposed |
| files | Plot read and edit counts by file for the previous session. | Use the shared report offset. | files-chart | gh ludex files --session -1 --format chart | cli.session files.command | agreed |
| files | Show recorded file activity and current file sizes for the previous session as JSON. | Use the shared report offset. | files-previous | gh ludex files --session -1 | cli.session files.command files.size | agreed |
| commands | Show recorded executions and output measurements for the latest session as JSON. | Use the default report offset. | commands-latest | gh ludex commands | cli.session commands.scope commands.bytes | agreed |
| cli.audit | Check local Codex and readable project history. Proposed output is JSON with exit 0 when ready and 1 otherwise. | No session offset is needed. | audit | gh ludex audit | cli.audit cli.audit-output cli.audit-exit | proposed output and exit |
| tokens | Show token report usage and explain offsets 0 and -1. | Help is available without session data. | tokens-help | gh ludex tokens --help | cli.session cli.help cli.tokens | agreed |
| files | Show file report usage and explain offsets 0 and -1. | Help is available without session data. | files-help | gh ludex files --help | cli.session cli.help files.command | agreed |
| commands | Show command report usage and explain offsets 0 and -1. | Help is available without session data. | commands-help | gh ludex commands --help | cli.session cli.help commands.scope | agreed |
| cli.audit | Show audit usage without checking Codex or history. List the log subcommand when available. | --help takes no value. | audit-help | gh ludex audit --help | cli.help cli.audit | agreed |
| files | Show file activity for the latest project session. | Use the default report offset. | files-latest | gh ludex files | cli.session files.command | agreed |
| commands | Report an argument error and exit nonzero. | The offset falls outside the recent ten-session window. | invalid-session | gh ludex commands --session -10 | cli.session commands.scope | agreed |
| commands | Rank command names and file paths and URLs by command row count. | Use a nonnegative limit per category. | commands-chart | gh ludex commands --format chart --limit 10 | cli.session cli.commands commands.entries | agreed |
| document-audit | Display the document changes newest first. | Read the project audit log automatically and default to a table. | document-audit-table | gh ludex audit log | document-audit.command | proposed |
| document-audit | Write the validated CSV to stdout. | --format csv preserves CSV row order. | document-audit-csv | gh ludex audit log --format csv | document-audit.command | proposed |
| document-audit | Show usage and supported formats. Exit 0. | --help takes no value. | document-audit-help | gh ludex audit log --help | document-audit.errors | proposed |

### Command execution report

#### Proposed Command Execution Report Example

```ts
import type { CommandReport } from "./report-types";

export const commandReport: CommandReport = {
  schemaVersion: 2,
  warnings: ["Full output was unavailable for one recorded command."],
  session: {
    id: "session-1",
    createdAt: "2026-01-01T12:00:00Z",
    updatedAt: "2026-01-01T12:02:00Z",
    durationMs: 120000,
    projectRoot: "/workspace/gh-ludex",
    gitCommit: null,
  },
  commands: [
    {
      threadId: "thread-2",
      agentRole: "explorer",
      command: "go test -v ./...",
      commandNames: ["go test"],
      filePaths: [],
      urls: [],
      outputBytes: 1000,
      modelOutputBytes: 400,
      capturedOutputTokensEstimate: 106,
      truncated: true,
      retainedPercent: 40,
    },
    {
      threadId: "thread-1",
      agentRole: null,
      command: "python3 scripts/check.py",
      commandNames: ["python3"],
      filePaths: ["scripts/check.py"],
      urls: [],
      outputBytes: null,
      modelOutputBytes: 285,
      capturedOutputTokensEstimate: null,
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
| Session trends and current codebase context | tokens.history | tokens |
| Delegated steps and separate child thread usage | tokens.subagents | tokens |
| GitHub CLI extension and its output | cli |  |
| Observed file reads and edits with current file metadata | files |  |
| Recorded shell executions and command output coverage | commands |  |
| Local Codex and project session readiness checks | cli.audit | cli |
| Document change history and CSV display | document-audit |  |

### Document audit log

#### Example Document Audit CSV

```csv
changed_at,principal,action,id,name,format,schemaId,scope,status,previous_status,changed_fields,characters_changed
2026-12-11T09:00:00Z,human:owner,create,4b7a4e7c-87b0-4fa8-8a3c-9b71c0a056f4,pagination-tests,csv,testing-results,topic:testing,draft,,,15
2026-12-11T09:10:00Z,agent:testing,update,4b7a4e7c-87b0-4fa8-8a3c-9b71c0a056f4,pagination-tests,csv,testing-results,topic:testing,draft,,[],6
2026-12-11T09:20:00Z,human:owner,update,4b7a4e7c-87b0-4fa8-8a3c-9b71c0a056f4,pagination-tests,csv,testing-results,topic:testing,approved,draft,"[""status""]",0
2026-12-11T10:00:00Z,agent:testing,delete,4b7a4e7c-87b0-4fa8-8a3c-9b71c0a056f4,pagination-tests,csv,testing-results,topic:testing,approved,,,15
```

### File activity report

#### Proposed File Activity Report Example

```ts
import type { FileReport } from "./report-types";

export const fileReport: FileReport = {
  schemaVersion: 1,
  warnings: [],
  session: {
    id: "session-1",
    createdAt: "2026-01-01T12:00:00Z",
    updatedAt: "2026-01-01T12:02:00Z",
    durationMs: 120000,
    projectRoot: "/workspace/gh-ludex",
    gitCommit: null,
  },
  files: [
    { path: "cmd/ludex/main.go", readCount: 2, editCount: 1, sizeBytes: 1840 },
    { path: "testdata/empty.txt", readCount: 1, editCount: 0, sizeBytes: 0 },
    { path: "/tmp/ludex-review.txt", readCount: 1, editCount: 0, sizeBytes: null },
  ],
  unresolvedOperations: [
    {
      description: "Recorded shell operation has no reliably identifiable file path",
      count: 2,
    },
  ],
  limitations: [
    "Counts cover file activity identifiable in the selected Codex session logs.",
    "File sizes were measured at invocation.",
  ],
};
```

### Report schemas

#### Shared Report Types

```ts
export interface SessionMetadata {
  id: string;
  // RFC 3339 UTC timestamps when recorded.
  createdAt: string | null;
  updatedAt: string | null;
  // Elapsed span between createdAt and updatedAt, including idle time.
  durationMs: number | null;
  // Absolute checkout root, or the invocation directory outside Git.
  projectRoot: string;
  gitCommit: string | null;
}

export interface SessionReport {
  schemaVersion: 1;
  session: SessionMetadata;
  warnings: string[];
}

export interface SessionDiscoveryError {
  schemaVersion: 1;
  error: {
    code: "session_discovery_failed" | "session_offset_unavailable";
    message: string;
  };
}

export interface TokenRow {
  threadId: string;
  agent: string;
  agentRole: string | null;
  turn: number | null;
  timestamp: string | null;
  durationMs: number | null;
  type: string;
  description: string;
  inputTokens: number | null;
  cachedInputTokens: number | null;
  outputTokens: number | null;
  reasoningOutputTokens: number | null;
}

export interface TokenReport extends SessionReport {
  currentCodebaseSizeBytes: number | null;
  rows: TokenRow[];
}

export interface FileActivity {
  path: string;
  readCount: number;
  editCount: number;
  sizeBytes: number | null;
}

export interface FileReport extends SessionReport {
  files: FileActivity[];
  unresolvedOperations: { description: string; count: number }[];
  limitations: string[];
}

export interface CommandExecution {
  threadId: string;
  agentRole: string | null;
  command: string;
  commandNames: string[];
  filePaths: string[];
  urls: string[];
  cwd?: string;
  outcome?: string;
  outputBytes: number | null;
  modelOutputBytes: number | null;
  capturedOutputTokensEstimate: number | null;
  truncated: boolean | null;
  retainedPercent: number | null;
}

export interface CommandReport extends Omit<SessionReport, "schemaVersion"> {
  schemaVersion: 2;
  commands: CommandExecution[];
}
```

### Token report

#### Proposed Token Report Example

```ts
import type { TokenReport } from "./report-types";

export const tokenReport: TokenReport = {
  schemaVersion: 1,
  warnings: [],
  currentCodebaseSizeBytes: 18400,
  session: {
    id: "session-1",
    createdAt: "2026-01-01T12:00:00Z",
    updatedAt: "2026-01-01T12:02:00Z",
    durationMs: 120000,
    projectRoot: "/workspace/gh-ludex",
    gitCommit: null,
  },
  rows: [
    {
      threadId: "thread-1",
      agent: "main",
      agentRole: null,
      turn: 1,
      timestamp: "2026-01-01T12:00:30Z",
      durationMs: 12000,
      type: "read",
      description: "Read two project files and delegated the command structure review",
      inputTokens: 1240,
      cachedInputTokens: 800,
      outputTokens: 96,
      reasoningOutputTokens: null,
    },
    {
      threadId: "thread-2",
      agent: "Aristotle",
      agentRole: "explorer",
      turn: 1,
      timestamp: "2026-01-01T12:01:00Z",
      durationMs: 8500,
      type: "read",
      description: "Reviewed the command definitions",
      inputTokens: null,
      cachedInputTokens: null,
      outputTokens: null,
      reasoningOutputTokens: null,
    },
    {
      threadId: "thread-1",
      agent: "main",
      agentRole: null,
      turn: 1,
      timestamp: "2026-01-01T12:02:00Z",
      durationMs: null,
      type: "subagent_result",
      description: "Received the command structure review from explorer",
      inputTokens: null,
      cachedInputTokens: null,
      outputTokens: null,
      reasoningOutputTokens: null,
    },
    {
      threadId: "thread-2",
      agent: "Aristotle",
      agentRole: "explorer",
      turn: null,
      timestamp: null,
      durationMs: null,
      type: "session_total",
      description: "Explorer thread total",
      inputTokens: 360,
      cachedInputTokens: null,
      outputTokens: 42,
      reasoningOutputTokens: null,
    },
  ],
};
```

