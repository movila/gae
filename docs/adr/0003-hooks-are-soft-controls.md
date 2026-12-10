# 0003. Hooks are soft controls; hard controls live outside the agent

Status: Accepted · Date: 2026-12-10

## Context
Agent hooks run on the developer's machine as the same operating-system user as the agent. The shell classifier that
maps a command to an action is best effort: `python -c`, a script or an alias can do what a blocked command does.
Codex's own hook documentation describes hooks as a guardrail rather than a complete enforcement boundary (as summarized
when this was written; check the current docs). Some tool paths do not fire hooks at all.

## Decision
Treat hooks as **soft controls**: they guide and intercept. Treat sandboxing, scoped credentials, protected branches,
required status checks and the CI gate as **hard controls**. Never describe a hook as a security boundary. Every hook
fails closed on its own errors, but a hook that is absent, disabled or untrusted is not detected by the hook itself.

## Considered options
- **Present hooks as enforcement.** Simpler to sell, but false, and it would lead people to skip the controls that work.
- **Skip hooks and rely on CI only.** Misses the cheapest place to stop a bad action, before it runs.

## Consequences
- The pull request gate re-evaluates what actually changed and checks the evidence, outside the agent's process.
- A repository gets protection only if it also requires the check and protects the files that configure it. `gae doctor`
  is the start of telling people where those are missing.
- Execution records ([ADR 0006](0006-execution-records-and-approval-outcomes.md)) exist to notice when a hook failed
  open or was bypassed.
