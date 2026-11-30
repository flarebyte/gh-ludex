export const tokenReport = {
  schemaVersion: 1,
  sessions: [
    {
      id: "00000000-0000-4000-8000-000000000001",
      createdAt: "2026-01-01T12:00:00Z",
      updatedAt: "2026-01-01T12:02:00Z",
      gitCommit: null,
      totals: {
        inputTokens: 1240,
        cachedInputTokens: 800,
        outputTokens: 96,
        reasoningOutputTokens: null,
      },
      groups: [
        {
          turn: 1,
          operationType: "read",
          description: "Read project configuration and command definitions",
          inputTokens: 1240,
          cachedInputTokens: 800,
          outputTokens: 96,
          reasoningOutputTokens: null,
          operations: [
            { type: "read", description: "Read two project files" },
            {
              type: "subagent",
              description: "Review the command structure",
              role: "explorer",
              childThreadId: "00000000-0000-4000-8000-000000000002",
              childUsage: {
                inputTokens: 360,
                cachedInputTokens: null,
                outputTokens: 42,
                reasoningOutputTokens: null,
              },
            },
            {
              type: "subagent_result",
              description: "Received the command structure review",
              childThreadId: "00000000-0000-4000-8000-000000000002",
            },
          ],
        },
      ],
    },
  ],
}
