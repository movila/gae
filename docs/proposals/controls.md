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

Future Protect capability: [privacy-safe evidence export](../evidence.md) should preserve hash-chain verification, CI re-evaluation, and attestation of the exact published bytes.

## Adoption in `gae.yaml`

Store the declaration in the tracked, protected `gae.yaml`. Pin the version and SHA-256 digest of the embedded
catalog. Any change to the embedded bytes changes the digest, even when the catalog version stays the same.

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

`gae doctor` rejects unknown control fields, IDs, versions, modes and parameters, duplicate IDs, and catalog pin
mismatches with a failing exit status. Hooks, CI, and other CLI commands continue to load the existing policy
and evidence settings. They fail on invalid YAML or errors decoding their settings as before. Workflows that
depend on the catalog report should pin a GAE version that supports it.

To upgrade a pinned catalog:

1. Run `gae doctor --catalog` with the new binary and save the exact output to a file. This command works with a stale pin.
2. Review the catalog version and the definitions for adopted controls. Hash the saved bytes with SHA-256 using
   a command such as `shasum -a 256 catalog.json`.
3. Submit a reviewed edit of `spec.controls.catalogVersion` and `catalogDigest` in `gae.yaml`. Prefix the digest with
   `sha256:` and update any adopted entries that changed. Run `gae doctor` with the new binary to validate the edit.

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

### Whole-file configuration validation

An unknown key in `gae.yaml` can leave an intended setting inactive. `gae doctor` checks the whole file.
Hooks and CI retain their existing configuration loader behavior.

- Report unknown and duplicate keys at any nesting depth, with their YAML paths.
- Report wrong value types and unsupported enum values with the same path detail.
- Keep valid legacy configurations working, including those without `spec.controls`.
- Test each case, including a misspelled key alongside the valid key.

### MCP findings from GAE

Approval of an MCP server covers its tools, including tools added later. The desktop planning tool in
[#24](https://github.com/movila/gae/pull/24) is a narrower usability case. Verify its runtime-reported source in a live
desktop session. Keep the existing MCP approval path when the source is missing or unrecognized. Treat tool names as
labels and limit the exception to the observed internal planning operation.

## Context-Bounded Modularity pilot

Start with a configurable physical-line threshold for tracked Go source in the current worktree. Exclude `_test.go`
files and source marked as generated by the Go convention. Show the path, line count, and threshold for each warning.
Exercise below, at, and above the limit, exclusions, subdirectory invocation, and a repository that never opted in.
Threshold warnings keep a successful exit status. A complete assessment reports whether any files exceeded the
threshold. Observed warnings verify warning behavior for that worktree. A complete assessment with no crossings
leaves warning behavior unverified. If a required file cannot be read, report the path and mark the assessment
incomplete. Invalid declarations fail before assessment with a diagnostic.

The first implementation accepts only `GAE-ARC-001` in `warn` mode. Its default threshold is 300 physical
lines. The seven protection definitions are catalog references. Their mechanisms continue to operate through
the existing settings and policies.

### Results from GAE

The paired task made `gae eval` reject unexpected arguments before reading an input file or standard input.
Both runs started at `f75345f`, read `cmd/gae/main.go` and `cmd/gae/doctor.go`, and made the same three-line
change in `main.go`. Both passed six CLI acceptance checks and the CLI package tests on the first attempt.

| Setting | Source files read | Files changed | Retries | Time to passing checks |
| --- | ---: | ---: | ---: | ---: |
| Advisory disabled | 2 | 1 | 0 | 7.6 s |
| Advisory enabled at 300 lines | 2 | 1 | 0 | 10.4 s |

The warning flagged the existing 497-line `main.go` and prompted consideration of extracting `cmdEval`.
The argument guard fit the existing handler, so the edit stayed in one file. The threshold remains advisory.
The same agent ran the disabled variant first and carried that context into the enabled run. Times include
deliberation and tools. The counts cover source files the agent read separately from the advisory scanner.
There was no independent review of the trial or per-run token measurement. One pair cannot establish an
efficiency or productivity effect.

### Pre-refactor baseline at `a9c011b`

The 300-line advisory completed and flagged both files below. Use the checks as anchors when assessing a real
follow-up task.

| File | Lines | Cohesion and operability |
| --- | ---: | --- |
| `cmd/gae/main.go` | 500 | The file holds CLI dispatch, evaluation, hook handling, and evidence commands. The paired `eval` fix was local to one handler. First check whether a future change needs more than that handler and its command test. |
| `internal/normalize/normalize.go` | 379 | The file shares action construction and tool dispatch across adapters and holds shell classification. `filesystem.go` already owns transfer target calculation. Verify whether another extraction would reduce the context needed across the paired adapter and parser tests. |

Both files remain intact. Review cohesion, dependencies, files read and changed, and verification results for an
actual maintenance task before splitting either file. Over five runs with a warm build cache, the median was
0.80 s for `go test -count=1 ./cmd/gae` and 0.82 s for `go test -count=1 ./internal/normalize ./internal/parity`.
These timings measure local verification. Reuse the same tests on both sides of a proposed split, and measure
agent time and context separately.

### Advisory dogfood on whole-file validation

The validation change started at `7d39c18` with the 300-line warning enabled. It flagged `cmd/gae/main.go`
(505 lines) and `internal/normalize/normalize.go` (416 lines). The existing files read directly for the change
were `cmd/gae/doctor.go`, `internal/config/config.go`, `internal/controls/catalog.go` and
`scripts/controls_acceptance.py`. The change updated those four files and added two focused Go files.
The warning prompted checking whether either flagged file was needed. The CLI already had a separate doctor
entry point, and the normalizer was outside the task. Neither file needed editing or splitting.

The first full local verification passed about three minutes after opening the worktree, with one build retry to
correct a Go range expression. The expected failures when running new cases against the baseline are separate
from that retry. This was one advisory run with no warning-off comparison or token measurement.

### Acceptance checks

The [acceptance script](../../scripts/controls_acceptance.py) exercises `gae doctor` in a disposable Git checkout.
Build the CLI from the revision under review and run the script from the repository root with Python 3.8 or newer.
Use `gae doctor --catalog` to inspect the definitions and obtain the exact bytes to pin.

```sh
go build -o bin/gae ./cmd/gae
bin/gae doctor --catalog > bin/control-catalog.json
digest=$(shasum -a 256 bin/control-catalog.json | cut -d ' ' -f 1)
python3 scripts/controls_acceptance.py bin/gae "sha256:$digest"
```

CI runs the same cases against the digest of the catalog it builds. Use `--baseline` only with a CLI built
before catalog support to reproduce the original behavior.

File length is a cue to examine context locality. A split can increase the number of files or dependencies a change
requires. For one representative change, record a baseline with the warning disabled, then repeat with it enabled
from the same starting revision and under the same task, agent settings and verification criteria. Record files read
and changed, retries, elapsed time to passing verification, and whether the change passed independent review. Record
tokens only where the agent exposes reliable usage. Report unavailable measurements explicitly. Treat the pilot as
exploratory and require comparable repeated runs before claiming an efficiency or productivity improvement.

## Conventions

A convention is a control whose parameters hold the repository's preference. It uses the catalog, adoption entries,
modes and three states above. These two controls are **design only**.

| Proposed ID | Outcome | Parameters | Structural check |
| --- | --- | --- | --- |
| GAE-DEL-003 | Branch names follow the repository's convention | `prefixes`, `exemptPrefixes` | The head branch starts with an allowed or exempt prefix |
| GAE-DEL-004 | Pull requests describe the required points | `requiredSections` | Each named heading exists and has text other than template comments |

Both start in `warn`. GAE supplies defaults; the repository chooses. For this repository a starting point would be:

```yaml
      - id: GAE-DEL-003
        version: "1.0.0"
        mode: warn
        parameters:
          prefixes: ["feat/", "fix/", "docs/", "refactor/", "chore/"]
          exemptPrefixes: ["codex/", "gae-pilot/"]
      - id: GAE-DEL-004
        version: "1.0.0"
        mode: warn
        parameters:
          requiredSections: ["Objective", "Changes", "Verification", "Risk"]
```

Match the PR's short head branch name with case-sensitive literal prefixes ending in `/`. For example, the
`codex/` exemption covers `codex/docs/update` and leaves `codex-tools/update` subject to the normal convention.
An empty exemption list applies the convention to all branches. Changes to either list go through `gae.yaml` review.

For PR descriptions, match configured names against second-level Markdown headings outside code blocks. Each
required heading must appear once and contain non-whitespace content after removing HTML comments. For GAE's
proposed defaults, Objective, Changes, Verification and Risk are required. Decisions and Related are optional.

- **Modes.** `guide` puts the convention where agents and people read it (`AGENTS.md`, the PR template). `warn` reports
  a deviation in CI and succeeds. `enforce` fails a check that the repository requires. A local hook may warn early, but
  it is not the enforcement point: a command can be written too many ways.
- **Native controls first.** Use the PR template for guidance, and the provider's own branch-name rule where the
  provider and plan offer one. GAE checks only what the platform cannot, and reports which of the two it relied on.
- **Deterministic.** Both checks are string and heading tests, with no model call. The branch name and PR body are
  untrusted input and are never interpolated into a shell command. A CI check must run again when the body is edited.
- **Structure is not quality.** A passing check shows that a `Risk` section has text. It does not show that the risk was
  assessed. That judgment stays with the reviewer, and a report must say which was checked.
- **Length is advice.** Aim for about 150 words in a PR description. It is writing guidance and is never checked.

## Implementation sequence

1. Use the embedded catalog and `gae doctor` warning already implemented in #22. Measure the GAE baseline before
   refactoring a flagged file. The protection entries stay references to their existing mechanisms.
2. Validate the entire configuration in `gae doctor` using the whole-file acceptance criteria above.
3. Introduce the [conventions](#conventions) one at a time in `warn` mode. Start with the PR sections check so
   reviewers can assess the verification information earlier.

Defer blueprints, exception management, centralized dashboards, regulatory mappings, and multi-agent scheduling
until demonstrated adoption warrants them. Keep [Minimum Effective Governance](../adr/0002-minimum-effective-governance.md),
simple implementation, and bounded context as design constraints.
