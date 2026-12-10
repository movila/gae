# Proposal: a small catalog of controls, and a manifest of which ones a repository adopts

Status: **Draft, not accepted.** Nothing here is implemented. Part of the [GAE documentation](../../README.md#documentation).

## Why

GAE's reasons live in [`docs/adr/`](../adr/README.md), but a user cannot yet see which rules GAE enforces, why, or which
of them *their* repository adopted. Two separate questions need separate answers:

- **What does GAE recommend, and why?** (framework decisions, maintained here, versioned with GAE)
- **What did this repository adopt, and is it actually enforced?** (a declaration, kept in the consumer's repository)

The goal is the smallest step that makes both answerable. It is not a compliance engine.

## Terms

- **Control:** one requirement with a stable ID, e.g. "agents may not edit governance files".
- **Framework decision:** why GAE recommends a control. Today these are GAE's own ADRs; they could be renamed later.
  A consumer's `docs/adr/` stays theirs, so the two never share a directory.
- **Adoption:** a repository declares it wants a control. It says nothing about whether the control works.
- **Conformance** means matching a version of this catalog. It is **not** regulatory compliance or a certification.

## First controls: only what already exists

Each row is mapped to code that exists today. IDs are `GAE-<AREA>-NNN`; the areas are a naming aid, not a taxonomy.

| ID | Control | Implemented by | Why (ADR) | Kind |
| --- | --- | --- | --- | --- |
| GAE-ACC-001 | Agents may not read secrets or sensitive paths | `policies/security` (secret and sensitive-path denies) | [0003](../adr/0003-hooks-are-soft-controls.md) | soft |
| GAE-ACC-002 | Local hooks deny intercepted governance-file changes. CI classifies these changes for non-author review. | `policies/security` (governance paths), `internal/ci` (review check) | [0003](../adr/0003-hooks-are-soft-controls.md) | soft locally, hard when the CI check is required |
| GAE-DEL-001 | No force push or direct push to a protected branch; merging a PR needs a human | `policies/delivery` | [0003](../adr/0003-hooks-are-soft-controls.md) | soft |
| GAE-DEL-002 | PR gate: denied changes fail; approval-class changes need a non-author approving review | `internal/ci`, [PR gate](../pr-gate.md) | none yet (gate rationale unwritten) | hard, if the check is required |
| GAE-EVD-001 | CI verifies hash-chain integrity and re-evaluates the evidence logs submitted by the candidate commit | `internal/evidence`, `internal/ci` | [0005](../adr/0005-evidence-trust-ladder.md) | hard when the CI check is required |
| GAE-EVD-002 | When attestations are required, CI verifies the submitted bundles against an approved key or signer identity | `internal/attest`, `internal/ci` | [0005](../adr/0005-evidence-trust-ladder.md) | hard when CI and attestation checks are required |
| GAE-REL-001 | When a workflow installs a released GAE binary, verify the pinned version, artifact digest and build provenance before execution | `scripts/install.sh`, `release.yml` | [0007](../adr/0007-pinned-verified-releases.md) | hard when required by the workflow (installer tests use a stand-in `gh`) |

For GAE-EVD-001, verify integrity and policy replay of changed logs included in the candidate commit. Hook logging is
best effort. Any assertion about evidence completeness needs its own check.

For GAE-EVD-002, verify that CI requires attestations and rejects a bundle from outside its trust configuration. The local
`evidence.sign` rule denies signing calls that the hook classifies. A person signs in a separate context.

The [protected PR gate](../pr-gate.md) builds GAE from protected `main`. Verify that its workflow, source and policy come
from the same trusted revision and that it assesses evidence from the recorded candidate commit. GAE-REL-001 applies
when a workflow consumes a released binary.

[Worktree-root resolution and diagnostics](../agents.md#task-worktrees) are available today. Enforcing one worktree per
active task remains a future control, alongside task contracts, telemetry, modularity and authorization for
`infra.apply` in CI (see [architecture](../architecture.md)).

## What a control definition holds

A short file per control, in the GAE repository: ID, version, objective, rationale, **cost**, how it is implemented,
how to verify it, and known limits. For example, GAE-ACC-001 would say plainly that the shell classifier is best effort
and that a script can still read a file. The limits are the part users most need.

## What a repository records

Where it goes matters: **`.gae/` cannot hold it.** `gae init` git-ignores `.gae/`, and the security policy treats it as
governance configuration, so a committed declaration there would be neither tracked nor editable by an agent. The
simplest home is a new section of the existing, tracked and protected `gae.yaml`:

```yaml
spec:
  controls:
    catalogVersion: "0.1.0"
    catalogRevision: "<full catalog commit SHA>"
    adopted:
      - id: GAE-ACC-001
        version: "1.0.0"
        mode: enforce
      - id: GAE-DEL-002
        version: "1.0.0"
        mode: enforce
      - id: GAE-REL-001
        version: "1.0.0"
    exceptions:
      - id: GAE-REL-001
        reason: "The pilot release uses a digest pin while build provenance is being rolled out"
        until: "2027-03-01"
```

The catalog version is a human-readable label. Pin the exact source commit, or the content digest for a packaged
catalog, in the declaration. The verifier must resolve that pin and record the resolved revision or digest in its
assessment. Changing the pin takes a reviewed edit to `gae.yaml`.

## Three states, reported separately

A repository can be at one of three levels for each control, and a report must not blur them:

1. **Declared:** listed under `adopted`.
2. **Configured:** the mechanism exists (for example the hooks are installed, `gae-gate.yml` is present).
3. **Verified:** evidence that it works (for example the ruleset requires the check, and a CI run shows the gate enforced).

Most checks of level 3 cannot be done from the repository alone. "Is `main` protected?" needs the GitHub API, so those
checks would be opt-in and would report **unverified** when they cannot run, never pass by default.

## Purpose and modes

A control need not restrict anything. It has one of three purposes:

- **Protect:** prevent an unacceptable outcome (the six controls above).
- **Guide:** establish a preferred practice, such as project structure, task size or decision records.
- **Optimize:** improve efficiency, such as loading only relevant instructions. This is a hypothesis until measured
  ([ADR 0002](../adr/0002-minimum-effective-governance.md) records that GAE has no such data yet).

Each adopted control also has a **mode**, and the mode limits how far it can be verified:

| Mode | Behavior | Can reach "verified"? |
| --- | --- | --- |
| `disabled` | Not adopted | n/a |
| `guide` | Instructions for agents and people (for example text in `AGENTS.md`) | Delivery only: the instruction is present and loaded. Whether an agent followed it needs separate evidence |
| `warn` | Detect a deviation and report it without blocking | Yes, if the deviation is observable |
| `enforce` | Block a nonconforming action where it can be blocked | Yes, if the check is tested |

GAE can only detect or enforce what it can observe: tool calls, file paths, diffs and CI results. It cannot see an
agent's reasoning, so it cannot verify that guidance was *followed*, only that it was *delivered*. Some guidance can be
paired with a check on an artifact. For "explain before executing", the agent drafts the explanation and a protected
gate could require it, plus an approval for the exact change; GAE could verify that the explanation exists and the
approval matches, but not that the explanation is accurate. That pairing is not built. The mechanism behind a control is
not always OPA: it may be a Rego rule, a CI check, a repository setting, a template or an instruction.

Three choices stay distinct: a **profile** (which controls are adopted), a **blueprint** (which starting project
structure) and a **mode** (whether GAE guides, warns or blocks at a given point).

A project layout ("blueprint") is a separate, larger idea. Principle, control, guardrail and blueprint are different
things: high cohesion is a principle, a file-length limit is a guardrail, a modular Go layout is a blueprint. Blueprints
are deferred; they are opinionated, and a wrong layout rule is worse than none. A first step would be a small Go CLI
reference repository plus one representative change task, measuring what an agent reads, edits and verifies, to test
whether the layout helps before GAE offers to scaffold it. For an existing repository, start by mapping its structure. Any broader scope would also change how
the README and [architecture](../architecture.md) describe GAE, in the same change as the first non-protective control.

## Phasing

1. **This proposal, then ADR 0009** if accepted: the ID scheme and the manifest location.
2. Control definition files for the requirements above, with each Rego rule or CI check referencing its ID.
3. `gae init` reads the same definitions to list controls and record choices. A profile becomes a named list of
   controls, replacing today's preset (`lightweight`, `team`).
4. `gae compliance check` for levels 1 and 2. Level 3 only where a check can be written and tested.

Stop after any step if it has not earned the next one.

## Open questions

- Which modes each control supports (some can only be `guide`).
- Is a Rego rule the right unit, or one control per outcome (several rules, one ID)? The table above uses the latter.
- Should the catalog ship inside the binary (like the policy packs) or be fetched? Either delivery method must
  expose the immutable catalog revision or digest so the verifier can match the declared pin.
- Does the CI gate fail on a declared-but-unconfigured control, or only report it? Failing is stricter and could block
  repositories that adopt gradually.
- Whether profiles can be defined by consumers, or only by GAE.

## Not covered here

Regulatory mapping, a central service, dashboards, automatic remediation, or any claim that adopting a control makes a
repository safe.
