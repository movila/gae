# Agent adapters

Part of the [GAE documentation](../README.md#documentation).

| | Claude Code | Codex |
| --- | --- | --- |
| Hook config | `.claude/settings.json` | `.codex/hooks.json` (must be trusted via `/hooks`) |
| Shell / MCP | `Bash`, `mcp__*` | `Bash`, `mcp__*` |
| File edits | `Edit`, `Write`, ... with `file_path` | `apply_patch`; paths parsed from the patch text |
| `allow` / `deny` | supported | supported |
| `approval` | `ask` (prompts you) | **blocked** by default (Codex `PreToolUse` cannot `ask`); with `--defer-approval`, handed to Codex's own prompt (see below) |

`internal/parity` asserts that the same actions get the same policy decision from both adapters.
The intended differences are how `approval` is surfaced and the Claude Code tools below.

## Built-in tools

For Claude Code, these agent coordination tools are `agent.internal`: `AskUserQuestion`, `ToolSearch`,
`TaskCreate`, `TaskUpdate`, `TaskGet`, `TaskList`, `SubagentHandback`, `ReportFindings` and `CronList`. They do
not run commands or write project files. The task list
[can be shared between sessions](https://code.claude.com/docs/en/interactive-mode#task-list), so `TaskCreate` and
`TaskUpdate` can change what another session sees, and `TaskGet` and `TaskList` can read what it wrote.
`Monitor` runs a command, so it gets the `Bash` rules; without a `command` it is unknown. Names match exactly, and
other unknown tools stay denied. Add a tool only when its documented effect is as limited, with acceptance cases.

`gae doctor` reports a hook as configured only when it runs the same `gae` binary as `doctor` itself, with the
arguments `gae agent configure` writes. Other forms, including wrappers, are reported as not verified.

## Planning tools

Planning tools only change the agent's own task list, so they are `agent.internal` and need no approval:
`TodoWrite`, `update_plan`, and, for Claude Code, `mcp__ccd_turn__update_plan` from its desktop app.

The last one arrives as an MCP call. It needs no approval only when both of these hold:

- the tool name is exactly `mcp__ccd_turn__update_plan`;
- Claude Code reports its server as `ccd_turn` with `source: "sdk"` and `built_in: true`, the desktop app's own
  ([hook input](https://code.claude.com/docs/en/hooks#pretooluse-input)).

With the origin missing or different, the call is an ordinary MCP call, and the prompt says which origin was
reported. Other tools on the `ccd_turn` server, other servers and other MCP operations still follow
`approvedMcpServers`. Logs keep the full tool name.

Limits:

- **The origin is what Claude Code reports.** GAE cannot verify it independently. Claude Code versions before
  2.1.274 report no origin, and versions that do not report `built_in` keep prompting.
- **Arguments are not inspected.** The exception rests on what the tool advertises, not on an audit of its code.
- **Older logs keep their classification.** Calls recorded as `mcp.call` are still approval-class at the PR gate.

## Task worktrees

Use a separate worktree and branch for each concurrent task. Run `gae init` and `gae agent configure`
from that worktree's root. `gae doctor` reports the root, branch, current commit, and `GAE_TASK_ID`,
and warns on a configured protected branch.

Hooks, `gae eval`, and `gae ci check` load `gae.yaml` from the checkout containing their working
directory, including when invoked from a subdirectory. Explicit file and policy paths retain their
invocation-relative meaning. Outside Git, GAE uses the working directory as the workspace.

## Codex approvals

`gae agent configure codex` installs three hooks: `PreToolUse` (every call), `PermissionRequest` (only when Codex is
about to prompt you) and `PostToolUse` (after a tool ran; it only records, it never answers). `PermissionRequest` can only **deny** in GAE; it never auto-approves, because that would skip the
review an `approval` decision exists to guarantee.

- Default: `approval` is blocked in `PreToolUse`. Safe, but you cannot approve anything.
- `gae agent configure codex --defer-approval`: `PreToolUse` stays silent on `approval`, and Codex shows its normal
  prompt. **Gap:** `PermissionRequest` "doesn't run for commands that don't need approval". If Codex's approval policy or
  sandbox decides a call needs no prompt, an `approval`-class action (e.g. `gh pr merge`) runs unreviewed. The docs do
  not say how `never`/`on-request` policies interact, so test this against your own Codex settings before relying on it.

Codex-specific gaps (from its hook docs): hosted tools such as web search are not intercepted, `write_stdin`
does not re-run the hook, and some tool paths can skip hooks. Hooks are not an enforcement boundary there either.

## Shell transfers

For simple literal copies, moves, and links, the shell classifier retains the stated paths and checks the target
that an existing destination directory could receive. This catches writes under the source basename. The policy
can refuse a backup that names a protected directory because command text alone cannot establish its effect.
Make those backups in a separate owner session.

The classifier does not resolve runtime filesystem state. Aliases, scripts, shell expansion, symlinks, and
unsupported options can change the effective targets. Back sensitive controls with scoped permissions or a
sandbox. Use the protected PR gate for repository delivery.
