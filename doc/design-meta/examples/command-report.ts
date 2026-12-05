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
