> ## Documentation Index
> Fetch the complete documentation index at: https://code.claude.com/docs/llms.txt

# Tools reference

Claude Code has access to a set of built-in tools. Skills run through the existing `Skill` tool.

| Tool | Description | Permission required |
| :- | :- | :- |
| `Agent` | Spawns a [subagent](https://code.claude.com/docs/en/sub-agents.md) with its own context window to handle a task. See [Agent tool behavior](#agent-tool-behavior) | No |
| `Bash` | Executes shell commands in your environment. See [Bash tool behavior](#bash-tool-behavior) | Yes |
| `EnterWorktree` | Creates an isolated [git worktree](https://code.claude.com/docs/en/worktrees.md) and switches into it | Some worktrees |
| `propose_skills` | Shows a card of proposed skills for you to review | No |
| `TaskOutput` | Removed in v2.1.277. Previously retrieved output from a background task | No |
| `WebSearch` | Performs web searches | Yes |

## Configure tools with permission rules and hooks

| Rule format | Applies to | Details |
| :- | :- | :- |
| `Bash(npm run *)` | Bash, Monitor | [Command pattern matching](https://code.claude.com/docs/en/permissions.md#bash) |
| `NotATool` | WebSearch | No specifier; allow or deny the tool as a whole |

## Bash tool behavior

| Variable | Meaning | Default |
| :- | :- | :- |
| `BASH_DEFAULT_TIMEOUT_MS` | How long a command may run | 120000 |
