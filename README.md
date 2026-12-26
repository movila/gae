# Governed Agentic Engineering (GAE)

GAE exists to **protect** against unsafe or unreliable agent actions, **guide** agents and repositories toward good
practice, and **optimize** the path to delivery.

The Claude Code and Codex adapters normalize supported tool calls into a **canonical action**. Embedded **OPA/Rego**
evaluates the same policies for both adapters and returns `allow`, `deny` or `approval`.

## Capabilities on main

- **Protect** supported actions through local hooks. This repository's protected PR gate independently assesses the
  candidate diff and submitted evidence with policy from protected `main`.
- **Guide** with `gae doctor` configuration diagnostics, the [Control Catalog](docs/proposals/controls.md), and the
  optional [Task Contract report](docs/architecture.md#task-contract-pilot). It compares committed paths with the
  scope in a GitHub issue or PR snapshot. A separate overlap check compares open PRs and local worktrees.
- **Optimize** by measuring delivery through the [adoption pilot](docs/pilots/second-repository.md). Modularity
  warnings and the Task Contract have been tried in GAE. The results establish a baseline for measuring value.

Check `gae version` and the [release notes](https://github.com/movila/gae/releases) when installing a binary.
`v0.1.2` predates the Task Contract and whole-file configuration validation.

```
agent tool call ──► adapter ──► canonical action ──► OPA (Rego packs) ──► allow | deny | approval
 (Claude Code,    (normalize)   spec/action.schema.json                       │
  Codex)
                                                                   evidence log (.gae/sessions/)
```

## Quick start

To try GAE from this source checkout, use the Go version in `go.mod` and install the `opa` CLI for policy tests.

```bash
go build -o bin/gae ./cmd/gae
./bin/gae doctor
./bin/gae eval -f examples/action-terraform-apply.json
```

The sample evaluates to `deny` and returns exit status 3.

For a repository without `gae.yaml`, `gae init --profile lightweight` selects the default preset.
`gae init --profile team` requires `GAE_TASK_ID` for Git commits checked by an agent hook.

### Set up GAE in another Git repository

Follow the [second-repository onboarding steps](docs/pilots/second-repository.md#onboard-one-application-repository)
with a [pinned, verified release](docs/releases.md#install-a-pinned-release). Start with `gae doctor` and the
application repository's existing CI and review process. The guide covers optional local hooks and how to verify
that Git ignores the generated files.

## What the reference policies do

| Pack | Rules |
| --- | --- |
| `core` | Decision precedence (deny > approval > allow > default deny); baseline allowed actions; MCP servers need to be approved |
| `security` | Deny secret/`.env`/key/SSH paths; agents cannot edit governance files (`gae.yaml`, hook configs, `CODEOWNERS`, `gae-*` workflows, `.github/gae/`) or sign evidence; in CI the same file changes need human approval |
| `infrastructure` | Deny local `terraform apply`-style changes; deny production cloud access; approval for non-prod cloud changes |
| `delivery` | Deny force pushes and pushes to protected branches; approval for PR merges; optional task-id requirement |

Run the policy tests with `opa test policies -v`, and the Go tests with `go test ./...`.

## Soft controls vs hard controls

A hook provides guidance and best-effort interception. Use sandboxing, scoped credentials, protected branches and
required CI for independently enforced controls. The Task Contract is advisory, and evidence verification covers
submitted records. See the [adapter limits](docs/agents.md) and the [protected gate's trust model](docs/pr-gate.md).

## Documentation

- [Architecture](docs/architecture.md): the pipeline, the packages and the design rules.
- [Agent adapters](docs/agents.md): Claude Code and Codex, and how `approval` is handled on each.
- [Protected PR gate](docs/pr-gate.md): enforcing policy on pull requests.
- [Evidence, attestations and execution records](docs/evidence.md): proving what the agent did.
- [Releases](docs/releases.md): installing gae pinned and verified.
- [Adoption and value validation](docs/pilots/second-repository.md): second-repository setup and comparison protocol.
- [Decision records](docs/adr/README.md): why the design is the way it is.
- [AGENTS.md](AGENTS.md): instructions for coding agents working in this repository.

## Layout

```
spec/            JSON schemas: canonical action, decision
policies/        Rego packs + tests (embedded in the binary)
internal/        engine (embedded OPA), normalize (vendor → canonical), config (gae.yaml),
                 ci (PR gate), evidence (hash-chained logs), attest (Sigstore), parity (cross-agent tests)
cmd/gae/         CLI: init, eval, hook, agent configure, ci check, evidence, doctor, version
scripts/         release-build.sh, install.sh (+ tests), capture-hook-payloads.sh
docs/            architecture, adapters, PR gate, evidence, releases, ADRs
.github/         release, CI and gate workflows for this repo
examples/        sample actions
```

## Roadmap

1. Prepare and verify a release containing the advisory Task Contract and configuration diagnostics.
2. Onboard one application repository and use a pinned binary on real maintenance work.
3. Compare equivalent tasks with and without GAE to measure elapsed time, rework, reviewer effort and verification
   outcomes. Use that evidence to choose the next deterministic improvement.

The [controls proposal](docs/proposals/controls.md#implementation-sequence) tracks conventions and catalog adoption.

## License and security

Licensed under the [Apache License 2.0](LICENSE). To report a vulnerability, see [SECURITY.md](SECURITY.md); please do not
open a public issue.
