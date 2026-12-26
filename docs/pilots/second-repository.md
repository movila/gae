# Second-repository adoption pilot: readiness

Assessed at `7d39c18`. With a locally built binary in an empty Git repository, `init`, both `agent configure`
commands, `doctor` and `eval` succeeded. **Not run:** a live agent session, the release installer against GitHub, and
any CI gate in a second repository.

## README and quickstart gaps

| README says or implies | What is true |
| --- | --- |
| Build `bin/gae`, then configure hooks | Hooks record the binary's **absolute local path** in `.claude/settings.json` and `.codex/hooks.json`. `init` does not ignore either file, so committing them can publish a home path and breaks on other machines. |
| The quickstart applies to your repository | It assumes the GAE checkout: `./bin/gae` and `examples/` do not exist elsewhere. |
| `init` writes `gae.yaml` | It also adds `.gae/` to `.gitignore`. |
| "Publish a first release" is next | `v0.1.2` is released. It predates #27, #29 and #30. |
| Release tooling "not yet exercised on GitHub" | Likely stale. Verifying a download's provenance was not checked here. |
| The example gate pins `v0.1.0` | That release predates the Control Catalog. |

Also observed while working in this repository:

- The hook denies `ToolSearch` as `tool.unknown`, so an agent cannot load deferred tools.
- It blocked commands that only mentioned governance file names: a read-only search, a PR merge, and writing
  documentation through a shell heredoc.
- `gae doctor` in a fresh Git worktree reports both hooks as not configured, because the hook files are untracked.
  Whether an agent session started there is still hooked is untested.

## Needed before the pilot

In order:

1. **Portable hook command** (for example `gae` on `PATH`), or clear instructions to keep hook files untracked.
   This touches hook configuration and needs its own change.
2. **A tested install path** for a second repository: the pinned installer with the `v0.1.2` digest, then `init`,
   `agent configure` and `doctor`.
3. **A gate decision.** This repository's protected gate builds GAE from its own source, so it cannot be copied. A
   pilot can start advisory with `examples/github-actions/gae-gate.yml`, which trusts the PR checkout and is not
   independent enforcement.
4. **The repository and success measures** (maintainer): setup time, wrongly blocked actions, checks that caught
   something real, and whether the team still uses it after two weeks.
