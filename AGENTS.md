# AGENTS.md

Instructions for coding agents (Claude Code, Codex, others) working in this repository. Keep it short; the reasons are in
[docs/architecture.md](docs/architecture.md) and [docs/adr/](docs/adr/README.md).

GAE is a governance tool: it decides what other coding agents may do. A mistake here weakens other people's controls, so
this repository is held to a stricter standard than most.

## Commands

```bash
go build -o bin/gae ./cmd/gae
gofmt -l .                   # must print nothing
go vet ./... && go test ./...
opa test policies && opa fmt --fail policies
scripts/install_test.sh      # installer tests (uses a stand-in gh)
```

Go version is whatever `go.mod` says. `opa` and `cosign` are needed for the full suite (the cosign tests skip without it).

## Layout

`policies/` Rego packs and their tests · `internal/normalize` vendor tool call → canonical action · `internal/engine`
embedded OPA · `internal/ci` PR gate and evidence checks · `internal/evidence`, `internal/attest` logs and signatures ·
`cmd/gae` CLI · `spec/` JSON schemas. Details: [docs/architecture.md](docs/architecture.md).

## Rules

1. **Verify independently.** For a material change (policy, normalizer, evidence, CI gate, installer), check it against
   acceptance criteria that were established independently of your implementation: a case or fixture written or reviewed
   before the change, or a review by someone other than the author where policy requires one. Regression tests you write
   alongside the code are welcome, but they share your assumptions and are not that check.
2. **Never weaken a control to make something pass.** Do not loosen a policy, a regex, a validation, a fail-closed path or
   a test to get green. If a control is wrong, say so and change it deliberately, with a test that shows the new behavior.
3. **Say what is untested.** Docs and PR descriptions must state what was run and what was not (for example, anything that
   needs a real GitHub release, a real keyless login, or a live agent session). Do not describe a hook as a security
   boundary; see ADR 0003.
4. **Protected files need a human.** When the GAE hooks are installed, its own rules deny agent edits to `gae.yaml`,
   `.claude/settings*.json`, `.codex/hooks.json` and `.codex/config.toml`, `.github/workflows/gae-*.yml`,
   `.github/gae/` and `CODEOWNERS`. By convention `.github/workflows/release.yml` and `policies/` need the same care, but
   no rule enforces that. Propose changes to any of these in their own PR; do not slip them into an unrelated change.
5. **Do not touch evidence.** Never edit or delete `.gae/` or `gae-evidence/`, and never run `gae evidence export --sign`
   or `cosign sign*`: attestations come from a person.
6. **Keep the commit trailer.** Agent-authored commits keep their `Co-Authored-By:` trailer. The CI gate uses it to decide
   that evidence is required.
7. **Do not push, merge, tag or change repository settings** unless the user asked for that specific action.
8. **Use secrets safely.** Never read or print `.env`, keys or tokens, and never put them in a log, a test or a PR.
9. **Publish no personal information.** This repository is public. Never commit, post or export a personal email address,
   home or temporary directory path, machine or user identifier, credential or unneeded personal detail. Use
   repository-relative paths and a GitHub `noreply` commit address. Before committing or publishing, inspect generated
   files, evidence logs included; if one holds such data, leave it out and tell the maintainer. Do not edit a log to
   clean it (rule 5). Rewriting history or deleting published artifacts needs the maintainer's explicit authorization.
   Raw session logs stay private and local. Before pushing, run `python3 scripts/privacy_check.py`; before committing an
   evidence log or posting PR text, run it on that file. It matches known shapes only, so still read session content.

## Git workflow

- Use one branch and one PR per coherent engineering objective. Multiple related commits can belong to the same PR.
- Use the [PR template](.github/pull_request_template.md) and reuse the task context. Aim for 150 words, focusing on the
  objective, rationale, and actual verification results. Link relevant issues, PRs, ADRs, or GAE sessions.
- Record durable architectural decisions in ADRs. Get explicit maintainer approval for security-sensitive or
  architectural changes. Reserve additional AI review for consequential changes or when requested.
- Parallel agents: one worktree and one branch per agent task, in areas that do not overlap. Agree on a shared interface
  before parallel work that depends on it. Merge one PR at a time, rebased on the latest `main`; `main` requires the `test`
  check on an up-to-date branch. Merged branches are deleted automatically.
- When agents share a milestone, use the existing issue or PR to name one driver per task and record the starting
  `main` SHA, intended write scope, and dependencies such as other PRs or shared interfaces. Agree on a handoff
  before editing another agent's scope. Record the exact reviewed head, checks run, and gaps. Refresh and rerun
  affected checks after a related PR lands.
- An agent may propose a merge-conflict resolution, but a conflict in a protected file (rule 4), `policies/`,
  `internal/normalize`, `internal/engine` or `internal/ci` needs explicit human review. Do not resolve it silently.
  Rationale and what is deferred: [ADR 0008](docs/adr/0008-lightweight-parallel-agent-workflow.md).

## Style

Keep changes small and reviewable. Prefer failing closed. Use comments to explain decisions.
