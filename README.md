# Governed Agentic Engineering (GAE)

**One governance framework. Any coding agent.**

GAE exists to **protect** against unsafe or unreliable agent actions, **guide** agents and repositories toward good
practice, and **optimize** the path to delivery.

GAE separates engineering governance from the agents doing the work, the way OPA separates policy from applications.
Tool calls from a coding agent are normalized into a **canonical action**, evaluated by **OPA/Rego** policy packs, and
answered with `allow`, `deny` or `approval`. Policies are written once and shared across agents.

> Status: Phase 1 prototype. Two adapters (Claude Code, Codex), four reference policy packs, no enterprise control plane yet.
>
> Today GAE mostly protects. Guidance so far is documents ([AGENTS.md](AGENTS.md), [decision records](docs/adr/README.md)), and optimization is an unmeasured hypothesis ([ADR 0002](docs/adr/0002-minimum-effective-governance.md)).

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
./bin/gae init                          # writes the default lightweight gae.yaml
./bin/gae agent configure claude-code   # hooks in .claude/settings.json
./bin/gae agent configure codex         # hooks in .codex/hooks.json (then run /hooks in Codex to trust them)
./bin/gae doctor                        # readiness checks
./bin/gae eval -f examples/action-terraform-apply.json
```

Use `gae init --profile lightweight` to select the default explicitly, or `gae init --profile team` to
require `GAE_TASK_ID` for Git commits checked by an agent hook. The preset writes its settings to
`gae.yaml` during initialization.

### Set up GAE in another Git repository

Install a [pinned, verified GAE release](docs/releases.md) and put `gae` on your `PATH`. From the root of the
new repository, add local Git exclusions before configuring the agents you use. The generated hooks contain the
absolute path to your GAE binary and belong in your local checkout.

```sh
gae init
printf '%s\n' '' '/.claude/settings.json' '/.codex/hooks.json' >> "$(git rev-parse --git-path info/exclude)"
gae agent configure claude-code
gae agent configure codex
gae doctor
git status --short --untracked-files=all
```

Review `gae.yaml` and the `.gitignore` update before committing. For Codex, use `/hooks` to trust the local hook.
Git exclusions apply to untracked files. Review any already tracked hook configuration separately.

## What the reference policies do

| Pack | Rules |
| --- | --- |
| `core` | Decision precedence (deny > approval > allow > default deny); baseline allowed actions; MCP servers need to be approved |
| `security` | Deny secret/`.env`/key/SSH paths; agents cannot edit governance files (`gae.yaml`, hook configs, `CODEOWNERS`, `gae-*` workflows, `.github/gae/`) or sign evidence; in CI the same file changes need human approval |
| `infrastructure` | Deny local `terraform apply`-style changes; deny production cloud access; approval for non-prod cloud changes |
| `delivery` | Deny force pushes and pushes to protected branches; approval for PR merges; optional task-id requirement |

Run the policy tests with `opa test policies -v`, and the Go tests with `go test ./...`.

## Soft controls vs hard controls

A hook is **not a security boundary**. GAE's shell classifier is best-effort: `python -c "..."`, scripts, or aliases can
do what a blocked command does. Treat GAE decisions as *soft controls* (guidance and interception) and back every policy
that matters with *hard controls*: sandboxing, scoped/temporary IAM credentials, protected branches and mandatory CI
gates. GAE should tell you where those are missing (`gae doctor` is the start of that).

## Documentation

- [Architecture](docs/architecture.md): the pipeline, the packages and the design rules.
- [Agent adapters](docs/agents.md): Claude Code and Codex, and how `approval` is handled on each.
- [Protected PR gate](docs/pr-gate.md): enforcing policy on pull requests.
- [Evidence, attestations and execution records](docs/evidence.md): proving what the agent did.
- [Releases](docs/releases.md): installing gae pinned and verified.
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

**Done (prototype):**
- Canonical action schema, embedded OPA engine and four reference policy packs.
- Claude Code and Codex adapters, including Codex `PermissionRequest` handling ([with a known gap](docs/agents.md)).
- File-level CI gate and the protected PR gate pilot ([docs](docs/pr-gate.md)).
- Evidence: hash-chained logs, optional HMAC, Sigstore attestations and execution records ([docs](docs/evidence.md)).
- Pinned, verified release tooling ([scripted, not yet exercised on GitHub](docs/releases.md)).

**Next:**
- Publish a first release and verify the provenance path end to end on GitHub.
- Task contracts, shared context resolution and readiness scoring.
- Policy distribution (OPA bundles), identity, telemetry and dashboards.

## License and security

Licensed under the [Apache License 2.0](LICENSE). To report a vulnerability, see [SECURITY.md](SECURITY.md); please do not
open a public issue.
