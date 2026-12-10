# 0008. Lightweight workflow for parallel agents

Status: Accepted · Date: 2026-12-10

## Context
Claude Code and Codex can work on this repository at the same time. A shared working directory lets them overwrite each
other. Git detects textual conflicts but not semantic ones (a changed signature, a policy that now contradicts another).
`main` previously required a pull request but no passing check, so two PRs that each passed CI could break `main` once
both merged.

## Decision
- Isolate agents with git worktrees: one worktree and one branch per task, in areas that do not overlap. Settle a shared
  interface first when tasks depend on it.
- Merge sequentially. The `Protect main` ruleset requires the `test` check and an up-to-date branch, so CI runs on the
  combined result. Merged branches are deleted automatically.
- An agent may propose a conflict resolution. Conflicts in protected files, policies, normalization, the engine or the CI
  gate need a human, because a silent merge there can weaken a control.

## Deferred, until real use shows the need
A task scheduler, automated conflict reconciliation, and enforcing a per-task `writeScope`. The last would reuse the
normalized file paths and task id, at the hook (soft) and at the PR gate (hard); nothing of it is built or tested.

## Consequences
- The ruleset has no bypass actors, so a broken `test` job blocks every merge until the ruleset or workflow is fixed.
- `test` does not run `gofmt -l .`, which `AGENTS.md` lists as a required check.
- Evidence logs are per worktree (`.gae/` is git-ignored), so export is needed in each one. This is not verified.
- Faster delivery from parallel agents is unmeasured, and review remains one person's capacity.
