# Architecture

Part of the [GAE documentation](../README.md#documentation). This page describes how the pieces fit together. The
reasons for the choices are in the [decision records](adr/README.md); operational detail is in the other pages.

## The pipeline

```
agent tool call ─► adapter ─► canonical action ─► policy (OPA/Rego) ─► decision ─► hook answer
 (Claude Code,    internal/    spec/action.        policies/ +          allow |      allow / ask /
  Codex)          normalize    schema.json         internal/engine      deny |       deny, in the
                                                                        approval     agent's own terms
                                          └──────► evidence entry (.gae/sessions/<session>.jsonl)
```

1. **Adapter** (`internal/normalize`): turns a vendor's tool call into one or more *canonical actions*. This is the only
   code that knows a vendor's tool names (`Bash`, `apply_patch`, `mcp__*`). A shell line such as `a && b` yields one
   action per segment, and the strictest decision wins. The shell classifier is best effort (see
   [ADR 0003](adr/0003-hooks-are-soft-controls.md)).
2. **Policy** (`policies/`, `internal/engine`): Rego packs under one package, `gae.authz`, evaluated by an embedded OPA.
   Runtime attributes (environment, principal, task id) come from `gae.yaml` and the process environment, never from the
   agent. `gae.yaml` is also exposed to the policies as `data.config`.
3. **Decision**: see below.
4. **Hook answer** (`cmd/gae`): the decision is translated into what that agent understands. The only intended difference
   between agents is how `approval` is surfaced ([agent adapters](agents.md)).
5. **Evidence** (`internal/evidence`): every decision is appended to a per-session, hash-chained log. Logging is best
   effort: a failure to write the log is reported on stderr and does not change the decision.

## How a decision is made

Policy packs contribute to three sets in package `gae.authz`: `deny`, `approval` and `allow`.
`policies/core/core.rego` combines them in this order:

1. any `deny` rule matched → **deny**;
2. else any `approval` rule matched → **approval**;
3. else an `allow` rule matched → **allow**;
4. else → **deny** ("default deny: no policy allows …").

Step 4 applies whenever **no allow or approval rule matches**, including for action types GAE recognizes. A recognized
type is not automatically permitted: only the types in `baseline_allowed` (and `mcp.call` for approved servers) have an
allow rule. For example, `infra.apply` has no allow rule at all, so it is denied in every channel, and
`cloud.resource.modify` only reaches `approval` in non-production environments. Adding a new action type therefore does
nothing until a pack says what to do with it.

**Known gap:** the `infrastructure` pack denies a *local agent's* `infra.apply` with the reason "must be applied by CI/CD", but
no rule allows `infra.apply` in the `ci` channel either, so default deny applies there too. Today nothing in GAE
authorizes an infrastructure apply from CI; a rule for that channel is still to be written.

When one tool call produces several actions, the most restrictive decision wins (deny, then approval, then allow).

## Components

| Path | Role |
| --- | --- |
| `spec/` | JSON schemas for the canonical action and the decision |
| `policies/` | Rego packs (`core`, `security`, `infrastructure`, `delivery`) and `policies_test.rego`; embedded in the binary |
| `internal/engine` | Compiles the packs and evaluates one action; also combines several decisions |
| `internal/normalize` | Vendor payload → canonical actions (`claude-code`, `codex`, and CI file changes) |
| `internal/config` | Loads `gae.yaml` and its defaults |
| `internal/evidence` | Hash-chained per-session logs, optional HMAC |
| `internal/attest` | Sigstore signing and verification through the `cosign` CLI |
| `internal/ci` | Evaluates a pull request's changed files and its evidence; correlates decisions with executions |
| `internal/parity` | Tests that the same action gets the same decision from both adapters |
| `cmd/gae` | The CLI: `init`, `eval`, `hook`, `agent configure`, `ci check`, `evidence`, `doctor`, `version` |
| `scripts/` | Release build, verifying installer (and its tests), a hook-payload capture helper |

## Design rules

- **Trusted attributes.** Environment, principal and task id come from `gae.yaml` / the runtime, never from the agent.
- **Fail closed.** If the hook cannot parse its input, load `gae.yaml`, compile policy or evaluate, it returns `deny`.
  Unknown tools become the action type `tool.unknown`, which no rule allows.
- **Policy is agent-independent.** Only `internal/normalize` knows about a vendor's tool names.
- **Deterministic and local.** GAE makes no model calls and no network calls when deciding; see
  [ADR 0002](adr/0002-minimum-effective-governance.md).
- **Say what a control does not cover.** Every page that documents a control lists its limits.

## Trust boundaries

What GAE can and cannot promise follows from where each piece runs:

- **On the developer's machine, inside the agent session**, hooks intercept tool calls. They share an operating-system
  user with the agent, so they are guidance and interception, not a boundary ([ADR 0003](adr/0003-hooks-are-soft-controls.md)).
- **In CI, outside the agent**, the gate re-evaluates what a pull request changes and checks the evidence, with the
  policy it trusts ([PR gate](pr-gate.md)). This is where a hard control can live, provided the repository also requires
  the check and protects the files that configure it.
- **With a person**, attestations bind evidence to a human identity ([evidence](evidence.md)).
- **In the release pipeline**, provenance ties a binary to the workflow that built it ([releases](releases.md)).

## Task-aware engineering governance milestone

GAE's long-term objective is secure, reliable and efficient engineering at organizational scale. The next milestone
applies Protect, Guide and Optimize across a complete engineering task, from defining the intended change to verifying
the reviewed revision. The existing hook policies and protected PR gate continue to govern intercepted actions and
delivery. Apply [Minimum Effective Governance](adr/0002-minimum-effective-governance.md) to every addition.

1. **Finish configuration validation.** Codex owns the open [doctor validation PR](https://github.com/movila/gae/pull/31),
   including its compatibility checks and modularity results. The maintainer owns acceptance and integration.
2. **Pilot one real task through an existing GitHub issue or PR.** Use the existing template and
   [worktree workflow](adr/0008-lightweight-parallel-agent-workflow.md). Record the objective, one driver, starting
   `main` SHA, intended write paths, dependencies, and acceptance checks before editing. At review, record the exact
   candidate SHA, checks, relevant catalog controls, evidence scope, and verification gaps. The maintainer selects the
   task and names the driver in that issue or PR before work starts. Review ownership is recorded there as well.
3. **Automate the repeatable check that earns its place.** The pilot driver records the results and proposes one
   bounded follow-up. Prefer deterministic checks using Git, GitHub, `gae.yaml`, or the
   [Control Catalog](proposals/controls.md). The maintainer selects the follow-up using the measured benefit and cost.
   The [existing conventions plan](proposals/controls.md#implementation-sequence) covers PR description warnings.

| Purpose | Pilot observation |
| --- | --- |
| Protect | Compare changed paths with the declared scope and record unexpected changes found before merge, false alarms, and missing verification. Keep the existing evidence and privacy rules for every public artifact. |
| Guide | Record which acceptance checks were available at task start and how many clarification or review round trips the task needed. |
| Optimize | Record files read and changed, retries, time to passing checks, and time spent collecting the measurements. Compare equivalent tasks with the existing workflow when available. Record unavailable data explicitly. |

A task reference links Git, GitHub and scoped evidence for review. The repository's existing policy and trust boundaries
determine authorization. Keep one worktree and PR per objective, with explicit non-overlapping write scopes and
dependencies. Integrate sequentially, refresh against `main` after related merges, and rerun affected checks.
Server-based coordination, scheduling, databases and dashboards remain deferred until measured demand warrants them.

### Task Contract pilot

**Owner** Codex. Claude independently reviewed the interface and acceptance cases. The doctor report builds on
[PR #31](https://github.com/movila/gae/pull/31). Claude owns the separate coordination work for detecting overlap
across tasks. The [existing controls proposal](proposals/controls.md#conventions) tracks conventions.

`GAE_TASK_ID` already flows from the hook process environment to `task.id` in the [canonical action](../spec/action.schema.json)
and into session evidence. The team policy checks that a task ID is present for intercepted commits. The ID
identifies related work and carries the trust of its source. The optional Task Contract report adds context at
task start and review while keeping the action schema, policy, evidence format and adoption pins compatible.

Use `gae doctor --task-context -` with a read-only JSON snapshot of one same-repository GitHub issue or PR.
The caller can use the existing GitHub CLI to obtain `url`, `number`, `title`, `body` and `assignees`, plus
`baseRefName`, `baseRefOid` and `headRefOid` for a PR. Pipe the snapshot on standard input or provide a file
outside the checkout. The flag opts in to a local assessment of that snapshot.

```sh
gh pr view 42 --json url,number,title,body,assignees,baseRefName,baseRefOid,headRefOid |
  gae doctor --task-context -
```

| Contract field | Source and fallback |
| --- | --- |
| Task ID and objective | Derive `owner/repo#number` from the GitHub reference. Use `## Objective` when present, otherwise use the title. Show a differing `GAE_TASK_ID` as a correlation warning. |
| Driver | Read `Task driver:` from the issue or PR. Otherwise use the sole GitHub assignee. Zero or multiple assignees leave the driver unverified. |
| Starting commit | Read `Starting commit:` as a full commit ID in the repository's object format. Record it once using Git at task start and retain it as handoff context across syncs. |
| Intended write scope | Read `Write scope:` as comma-separated repository-relative files or directory prefixes ending in `/`. A prefix matches on a path-component boundary. Require an explicit scope before assessing it. |
| Dependencies and constraints | Read optional `Dependencies:` and `Constraints:` declarations from the same handoff. Preserve them as human-readable context and report absent values as undeclared. |
| Acceptance and verification | Reuse `## Acceptance criteria` when present and `## Verification` for planned checks and actual results. Report each section as present or undeclared. The reviewer verifies outcomes and check receipts against the candidate SHA. |

Reuse the existing issue or PR text. Put short metadata lines in its handoff or `## Decisions` section when the
repository cannot derive the value. Read each declaration once outside comments and fenced code blocks, and mark
duplicates or conflicts as unverified. Show field sources and the assessed Git revision. Resolve the GitHub reference
against the checkout's repository before interpreting it. Treat titles, bodies and metadata as data. Never evaluate
embedded commands or fetch linked resources during the report.

Before editing, the driver runs the report to check the plan. Before review, run it on the candidate commit and
compare committed changes against the self-declared scope in the snapshot. Reuse the PR gate's merge-base diff
from local `origin/main` to the candidate and count both sides of a rename. This excludes changes incorporated
from `main` and keeps the comparison independent of the declared start. Report the base and candidate SHAs.
For a PR snapshot, assess scope only when it targets `main` and its base and head match the local refs.
Report a missing base or a stale snapshot as unverified. Report an empty diff as no committed changes.

Absolute, traversal and wildcard expressions are invalid scope declarations. Outside-scope paths produce
advisory findings. Missing, malformed or out-of-date context produces an explicit unverified result. These
findings preserve the normal doctor exit status, including existing configuration errors. The report covers
committed paths. Local edits, ignored files, other worktrees and activity outside Git are outside that observation.
The reviewer confirms scope amendments and checks verification against the candidate. Existing repository policies
and trusted `main` govern authorization and the required gate.

The pilot targets review handoffs that cite an older candidate after a sync, as happened when
[#29](https://github.com/movila/gae/pull/29) and [#30](https://github.com/movila/gae/pull/30) needed fresh checks.
It costs one explicit snapshot per assessment, a local read and Git diff, and the time to record any missing
start or scope metadata in the existing task discussion. The usual PR workflow remains available for one-line fixes.
Implementation is one doctor entry point with parsing and comparison tests. Use the catalog's declared and
unverified vocabulary. Record stale handoffs and scope discrepancies caught before review, false alarms, review
round trips and preparation time. If the pilot adds handoff work without finding a useful discrepancy, keep the
existing workflow and defer the report. Use the measured results before changing the pinned catalog.

The [Task Contract acceptance runner](../scripts/task_contract_acceptance.py) exercises the proposed interface using
synthetic provider data and disposable Git checkouts. Compare normal doctor output against a baseline binary and
run the new report cases against the candidate before opening the implementation PR.
