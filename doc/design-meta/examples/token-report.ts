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
