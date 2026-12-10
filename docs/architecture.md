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
