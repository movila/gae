# 0004. On Codex, block approval-class actions by default; deferring to Codex's prompt is opt-in

Status: Accepted · Date: 2026-12-10

## Context
GAE's `approval` result means "a person must decide". Claude Code can express that as `ask`. Per Codex's hook
documentation (read through a summarizing fetch, so verify against the current docs): a `PreToolUse` hook that returns
`ask` is not supported, the hook is marked failed and the tool call **continues**; `PermissionRequest` runs only when
Codex is already about to prompt, and accepts only allow or deny; printing nothing hands the request back to Codex's
normal prompt.

## Decision
- By default the Codex adapter turns `approval` into `deny` in `PreToolUse`, with a reason that says why.
- `gae agent configure codex --defer-approval` makes `PreToolUse` silent on `approval` so Codex shows its own prompt.
- The `PermissionRequest` hook is installed either way and can only **deny**. GAE never returns `allow` there, because that
  would skip the human review an `approval` decision exists to guarantee.

## Consequences
- Default mode is safe but you cannot approve anything on Codex, and the agent may retry after being blocked.
- Defer mode has a **gap**: if Codex's approval policy or sandbox decides a call needs no prompt, `PermissionRequest`
  never runs and an approval-class action proceeds unreviewed. The docs do not say how the `never` and `on-request`
  policies interact, so test against your own settings.
- Review still happens in the pull request, where the gate requires a non-author approval.
