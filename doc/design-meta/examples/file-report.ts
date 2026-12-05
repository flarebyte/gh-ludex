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
