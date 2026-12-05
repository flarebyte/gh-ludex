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
