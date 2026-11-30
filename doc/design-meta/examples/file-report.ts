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
