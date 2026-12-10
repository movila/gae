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
| GAE-ACC-002 | Agents may not edit governance files or sign evidence; in CI such changes need human approval | `policies/security` (governance and `evidence.sign` rules) | [0003](../adr/0003-hooks-are-soft-controls.md), [0005](../adr/0005-evidence-trust-ladder.md) | soft locally, hard in CI |
| GAE-DEL-001 | No force push or direct push to a protected branch; merging a PR needs a human | `policies/delivery` | [0003](../adr/0003-hooks-are-soft-controls.md) | soft |
| GAE-DEL-002 | PR gate: denied changes fail; approval-class changes need a non-author approving review | `internal/ci`, [PR gate](../pr-gate.md) | none yet (gate rationale unwritten) | hard, if the check is required |
| GAE-EVD-001 | Decisions are logged to a hash-chained file and re-evaluated by CI's policy | `internal/evidence`, `internal/ci` | [0005](../adr/0005-evidence-trust-ladder.md) | hard in CI |
| GAE-REL-001 | The gate's binary is installed from a pinned, provenance-verified release | `scripts/install.sh`, `release.yml` | [0007](../adr/0007-pinned-verified-releases.md) | hard (untested on GitHub) |

Not controls yet, because nothing implements them: an `infra.apply` allow rule for CI (see the known gap in
[architecture](../architecture.md)), task contracts, telemetry, modularity or workspace isolation. Adding a control with
nothing behind it would only produce a catalog of aspirations.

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
    adopted:
      - id: GAE-ACC-001
        version: "1.0.0"
      - id: GAE-DEL-002
        version: "1.0.0"
    exceptions:
      - id: GAE-REL-001
        reason: "Pilot; installing from source until the first release"
        until: 2027-03-01
```

No separate lock file at first. Pinning the version in `gae.yaml` is enough to make an upgrade a reviewed change.

## Three states, reported separately

A repository can be at one of three levels for each control, and a report must not blur them:

1. **Declared:** listed under `adopted`.
2. **Configured:** the mechanism exists (for example the hooks are installed, `gae-gate.yml` is present).
3. **Verified:** evidence that it works (for example the ruleset requires the check, and a CI run shows the gate enforced).

Most checks of level 3 cannot be done from the repository alone. "Is `main` protected?" needs the GitHub API, so those
checks would be opt-in and would report **unverified** when they cannot run, never pass by default.

## Phasing

1. **This proposal, then ADR 0009** if accepted: the ID scheme and the manifest location.
2. Control definition files for the six above, with each Rego rule or CI check referencing its ID.
3. `gae init` reads the same definitions to list controls and record choices. A profile becomes a named list of
   controls, replacing today's preset (`lightweight`, `team`).
4. `gae compliance check` for levels 1 and 2. Level 3 only where a check can be written and tested.

Stop after any step if it has not earned the next one.

## Open questions

- Is a Rego rule the right unit, or one control per outcome (several rules, one ID)? The table above uses the latter.
- Should the catalog ship inside the binary (like the policy packs) or be fetched? Embedding avoids a network call and
  pins the version to the binary; fetching lets the catalog move faster than releases.
- Does the CI gate fail on a declared-but-unconfigured control, or only report it? Failing is stricter and could block
  repositories that adopt gradually.
- Whether profiles can be defined by consumers, or only by GAE.

## Not covered here

Regulatory mapping, a central service, dashboards, automatic remediation, or any claim that adopting a control makes a
repository safe.
