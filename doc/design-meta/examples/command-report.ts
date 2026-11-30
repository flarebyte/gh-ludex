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
