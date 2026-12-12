# Decision records

Part of the [GAE documentation](../../README.md#documentation). Each record is short: context, the decision, the options
considered and the consequences, including what is **not** tested or known. When a decision changes, add a new record
that supersedes the old one instead of rewriting history.

| # | Decision |
| --- | --- |
| [0001](0001-embedded-opa.md) | Evaluate policy with OPA embedded in a single Go binary |
| [0002](0002-minimum-effective-governance.md) | Minimum Effective Governance |
| [0003](0003-hooks-are-soft-controls.md) | Hooks are soft controls; hard controls live outside the agent |
| [0004](0004-codex-approvals.md) | On Codex, block approval-class actions by default; deferring to Codex's prompt is opt-in |
| [0005](0005-evidence-trust-ladder.md) | Evidence: per-session hash chain, then HMAC, then a person's Sigstore attestation |
| [0006](0006-execution-records-and-approval-outcomes.md) | Record what ran, and treat approval outcomes as inference |
| [0007](0007-pinned-verified-releases.md) | Install gae from a pinned, verified release, never from the pull request |
| [0008](0008-lightweight-parallel-agent-workflow.md) | Lightweight workflow for parallel agents |
| [0009](0009-control-catalog-and-adoption.md) | Control catalog and repository adoption |

Not yet recorded: the protected PR gate ([docs](../pr-gate.md)). Its rationale should be written by whoever made that
decision.

## Template

```
# NNNN. Title

Status: Proposed | Accepted | Superseded by NNNN · Date: YYYY-MM-DD

## Context
## Decision
## Considered options
## Consequences   (include what is untested or unknown)
```
