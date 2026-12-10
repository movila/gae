# 0006. Record what ran, and treat approval outcomes as inference

Status: Accepted · Date: 2026-12-10

## Context
A log of decisions shows what hooks said, not what happened. It would be useful to show that a person approved an
approval-class action, but neither Claude Code nor Codex exposes that: Codex `PermissionRequest` fires before the answer,
there is no "denied" event, and `PostToolUse` carries no approval field (per their documentation as summarized when this
was written).

## Decision
- Install a post-execution hook (`PostToolUse`, plus `PostToolUseFailure` for Claude Code) that records, without ever
  answering, that a call ran. A call that ran and failed still counts as executed.
- CI compares decisions with executions per session and reports: ran although denied, ran with no recorded decision, and
  executed although CI policy denies it.
- Report "approval-class calls that never ran" only as an **inference** (declined, blocked by the adapter, or abandoned),
  and never as proof of human review. The review that counts is the non-author pull request approval.

## Consequences
- Calls are joined through `tool_use_id`. Neither tool's documentation states that the id is identical across the events,
  so this is **unverified**; if it differs, every executed call is reported as "no decision recorded", which fails loudly.
  `scripts/capture-hook-payloads.sh` checks it on a real install (the check could not be run when this was written).
- A cancelled tool does not fire `PostToolUseFailure` in Claude Code, so an interrupted call can look as if it never ran.
- Sessions without post-execution entries get no conclusions.
