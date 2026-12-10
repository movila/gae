# 0001. Evaluate policy with OPA embedded in a single Go binary

Status: Accepted · Date: 2026-12-10

## Context
GAE must decide, for every tool call an agent makes, whether it is allowed. The decision has to be deterministic,
auditable, writable by people who are not the authors of GAE, and the same for every agent. The CLI also runs as a
short-lived process per hook call, so installation and start-up cost matter.

## Decision
Write policy in Rego and evaluate it with the OPA Go library compiled into the `gae` binary. Policy packs are embedded
with `go:embed`; a directory can override them (`--policies`). One static binary, no daemon, no network.

## Considered options
- **Shell out to the `opa` binary.** Smaller binary, but a second install on every developer machine and CI runner, and
  a second process per decision.
- **A custom rule format.** Easy to start, but every feature (sets, partial evaluation, tests, tooling) becomes our code,
  and nobody already knows it.
- **Model-based review of each action.** Rejected: non-deterministic, adds tokens and latency to every call, and cannot
  be tested like code. See [ADR 0002](0002-minimum-effective-governance.md).

## Consequences
- Policies are testable with `opa test` and reused unchanged by the hooks and by CI.
- The binary is about 30 MB, and building it needs a current Go toolchain (the latest OPA did not build on Go 1.17).
- Every hook call compiles the packs again. Measured cost is about 2 ms over process start (see ADR 0002), which is why no
  cache or resident policy service exists.
