# Agent adapters

Part of the [GAE documentation](../README.md#documentation). Moved from the README unchanged except for heading levels and link paths.

| | Claude Code | Codex |
| --- | --- | --- |
| Hook config | `.claude/settings.json` | `.codex/hooks.json` (must be trusted via `/hooks`) |
| Shell / MCP | `Bash`, `mcp__*` | `Bash`, `mcp__*` |
| File edits | `Edit`, `Write`, ... with `file_path` | `apply_patch`; paths parsed from the patch text |
| `allow` / `deny` | supported | supported |
| `approval` | `ask` (prompts you) | **blocked** by default (Codex `PreToolUse` cannot `ask`); with `--defer-approval`, handed to Codex's own prompt (see below) |

`internal/parity` asserts that the same actions get the same policy decision from both adapters.
The only intended difference is how `approval` is surfaced.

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
