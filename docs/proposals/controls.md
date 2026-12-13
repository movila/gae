# Proposal: a small catalog of controls and how repositories adopt them

Status **Proposed** · [ADR 0009](../adr/0009-control-catalog-and-adoption.md)

The catalog explains what GAE recommends. A repository's adoption declaration records which controls it chose.
`gae doctor` should report what is configured and what the available evidence verifies. Conformance is scoped to a
catalog revision, a repository, and the checks performed.

## Control definitions

Give each control one stable ID per outcome. Organize definitions by engineering concern, such as access, delivery,
evidence, release, or architecture. A definition can serve any combination of **Protect**, **Guide**, and **Optimize**.
For instance, a modularity warning can guide changes today and support an optimization experiment later.

Each definition records its ID and version, purposes, objective, rationale, applicability, supported modes,
implementation, verification criteria, operating cost, limitations, and failure behavior. Link to existing ADRs for
rationale. One outcome can use several mechanisms, such as an OPA rule and a GitHub ruleset. Other outcomes can use
static analysis, instructions, templates, or CI checks.

## First controls

The first seven rows map to mechanisms that exist today. The final row is the first proposed guidance pilot.

| ID | Outcome | Mechanism and scope | Rationale |
| --- | --- | --- | --- |
| GAE-ACC-001 | Deny intercepted access to secrets or sensitive paths | Rego and agent hooks. Shell classification is best effort. | [0003](../adr/0003-hooks-are-soft-controls.md) |
| GAE-ACC-002 | Protect governance files | Hooks deny intercepted writes. The PR gate requires a non-author review for approval-class changes. | [0003](../adr/0003-hooks-are-soft-controls.md) |
| GAE-DEL-001 | Restrict agent Git operations on protected branches and require approval for PR merges | Rego and agent hooks. Scope is intercepted operations. | [0003](../adr/0003-hooks-are-soft-controls.md) |
| GAE-DEL-002 | Reject denied changes and require a non-author review for approval-class changes | The protected PR gate evaluates the candidate against the trusted revision and publishes a status on the evaluated commit. | [Protected PR gate](../pr-gate.md) |
| GAE-EVD-001 | Verify integrity and re-evaluate submitted evidence | CI checks changed logs from the candidate commit. Claims about capture completeness need separate evidence. | [0005](../adr/0005-evidence-trust-ladder.md) |
| GAE-EVD-002 | Verify submitted attestations against the configured trust policy | CI checks bundles when attestation is required. A person signs in a separate context. | [0005](../adr/0005-evidence-trust-ladder.md) |
| GAE-REL-001 | Verify the pinned version, digest, and provenance before using a released binary | The verifying installer applies to workflows that consume released binaries. This repository's protected PR gate builds from protected `main`. | [0007](../adr/0007-pinned-verified-releases.md) |
| GAE-ARC-001 | Keep the context needed for a safe change bounded | Proposed opt-in source file length warning in `gae doctor`. Start with Go and report threshold crossings for review. | [0009](../adr/0009-control-catalog-and-adoption.md) |

## Adoption in `gae.yaml`

Store the declaration in the tracked, protected `gae.yaml`. Pin the digest of the shipped catalog bytes. The
catalog version is a human-readable label. The proposed CLI would use an embedded catalog and report its resolved
digest. A catalog upgrade takes a reviewed edit. Changing catalog metadata alone leaves runtime policy unchanged.

This example is a design sketch for the first opt-in control.

```yaml
spec:
  controls:
    catalogVersion: "0.1.0"
    catalogDigest: "sha256:<digest of the shipped catalog>"
    adopted:
      - id: GAE-ARC-001
        version: "1.0.0"
        mode: warn
        parameters:
          maxFileLines: 300
```

Every adoption entry has an explicit mode. Leaving a control out of `adopted` disables it. Profiles can later offer
named selections of controls. Today `lightweight` and `team` remain configuration presets.

Reject unknown control fields, IDs, versions, modes and parameters, duplicate IDs, and catalog pin mismatches. Report
invalid declarations with a failing exit status. Preserve existing behavior for configurations without a controls
section. Older binaries can ignore the proposed fields, so repository workflows that depend on them must pin a
GAE version that supports them.

## What `gae doctor` reports

| State | What the report needs |
| --- | --- |
| Declared | A valid control entry appears in the repository's adoption declaration. |
| Configured | The mechanism is present with the required settings in the assessed scope. |
| Verified | Evidence shows the configured mechanism achieved its expected result in that scope. |

Report the scope and evidence source with each verification result. If evidence is missing or the check cannot run,
report **unverified** and give the reason. Checks that need a provider API, such as verifying the GitHub ruleset,
are opt-in. The first implementation can report local facts without network access.

| Mode | Verification criterion |
| --- | --- |
| `guide` | Verify delivery only when there is evidence the instruction reached the assessed task. File presence establishes configuration. Artifact or tool observations can separately support a claim about adherence. |
| `warn` | Observe the configured mechanism report a known deviation without blocking at the point under assessment. |
| `enforce` | Observe the configured mechanism block a known deviation at the point under assessment. A local hook result verifies interception at that hook. For protected delivery, check both the required ruleset and the protected gate's result. |

For example, a future Explain Before Execute control could combine guidance on writing the explanation with a
separate check for an explanation and approval tied to the proposed change. Assessing the explanation's accuracy
requires separate evidence.

### Strict configuration validation

An ignored setting looks like a control and does nothing. Today unknown keys in `gae.yaml` are silently accepted, so a
misspelled or invented key (for example a tool-level MCP list) changes no decision and raises no error. The strict
parsing described above covers the controls section; the same is required of the whole file. Acceptance criteria:

- `gae doctor` exits with a failure and names the path of any unknown or duplicate key, at any depth.
- A value of the wrong type, or an unsupported enum value, fails the same way.
- A file that uses only supported keys, including one with no controls section, passes unchanged.
- Each case has a test, including a misspelled key next to a correct one.

To decide before implementing: whether the hook should also refuse an invalid file. Failing closed matches GAE's design
rules, but one typo would then block every tool call. This is follow-up work, not part of the warning pilot.

## Context-Bounded Modularity pilot

Start with a configurable physical-line threshold for tracked Go source in the current worktree. Exclude `_test.go`
files and source marked as generated by the Go convention. Show the path, line count, and threshold for each warning.
Exercise below, at, and above the limit, exclusions, subdirectory invocation, and a repository that never opted in.
Threshold warnings keep a successful exit status. If a required file cannot be read, report the affected path and
leave the scan unverified. Invalid declarations fail with a diagnostic.

### Acceptance checks

The [acceptance script](../../scripts/controls_acceptance.py) exercises `gae doctor` in a disposable Git checkout.
Build the CLI from the revision under review and run the script from the repository root with Python 3.8 or newer.
Use `--baseline` with the current CLI to confirm the legacy behavior and record the proposed cases it still fails.

```sh
go build -o bin/gae ./cmd/gae
python3 scripts/controls_acceptance.py --baseline bin/gae
```

For the implementation PR, run the same cases with the digest of the catalog shipped by that build.

```sh
python3 scripts/controls_acceptance.py bin/gae "$GAE_CATALOG_DIGEST"
```

Set `GAE_CATALOG_DIGEST` to the shipped `sha256:…` digest. This run must pass every case. The script is run
explicitly during the design review. Add it to CI when the catalog is implemented and CI can obtain the digest
from the build.

File length is a cue to examine context locality. A split can increase the number of files or dependencies a change
requires. For one representative change, record a baseline with the warning disabled, then repeat with it enabled
from the same starting revision and under the same task, agent settings and verification criteria. Record files read
and changed, retries, elapsed time to passing verification, and whether the change passed independent review. Record
tokens only where the agent exposes reliable usage. Report unavailable measurements explicitly. Treat the pilot as
exploratory and require comparable repeated runs before claiming an efficiency or productivity improvement.

## Findings from dogfooding

Running the hooks on this repository showed that the Claude desktop task-list tool (`mcp__ccd_turn__update_plan`) asks
for approval on every call. These are design findings; none of them is implemented.

- **Classify equivalent operations alike.** `TodoWrite` and `update_plan` already become `agent.internal`; the desktop
  task list does the same job and becomes `mcp.call`. A tool may join that list when its documented effect is limited to
  the agent's own planning state, with no file, network or permission effect. Match the exact full tool name, never a
  server or a prefix.
- **Trust assumption.** Exact-name classification trusts that the name `mcp__ccd_turn__update_plan` is served by the
  desktop app. GAE cannot verify where a tool comes from, and `.mcp.json` is not a protected file, so another server
  configured under that name would be trusted too. This stays an assumption until provenance can be verified.
- **Approving a server is broader.** It approves every tool the server has now or gains later. There is no tool-level
  approval today.
- **A local, uncommitted config change is a temporary workaround.** Adding a server to `approvedMcpServers` in one
  checkout is not reviewed, does not reach CI, and can be lost or committed by accident. Remove it once the exact-name
  classification is on `main`.

### Delivery comes first

A solo maintainer cannot currently deliver approval-class changes, including any change to `gae.yaml`, because the gate
requires a reviewer other than the PR author. Resolve this before the changes above, so that they go through the
intended process. The protected gate stays as it is.

The direction is to pilot separate GitHub identities with native forks and reviews: agents open pull requests under
their own identity and the maintainer reviews them. Custom signed authorization
([#20](https://github.com/movila/gae/pull/20)) is a deferred alternative. The pilot separates nothing if an agent
session can use the maintainer's credentials, so that is its first thing to verify. Whether the gate handles a pull
request from a fork is also untested.

## Implementation sequence

1. Review this proposal and ADR 0009.
2. In a separate PR, add the minimal embedded catalog, strict adoption parsing, and lightweight `gae doctor` reporting
   for the warning pilot. Use the existing protection controls as catalog references. Each verification result needs
   evidence from its own mechanism.
3. Run the pilot and use the findings to decide which definitions, modes and profile presets should ship next.

Defer blueprints, exception management, centralized dashboards, regulatory mappings, and multi-agent scheduling
until demonstrated adoption warrants them. Keep [Minimum Effective Governance](../adr/0002-minimum-effective-governance.md),
simple implementation, and bounded context as design constraints.
