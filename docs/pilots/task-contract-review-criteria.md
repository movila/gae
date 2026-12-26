# Task Contract: review criteria

Written at `7d39c18`, before any Task Contract proposal was available to the reviewer, so the review does not start
from the design's own assumptions. This is not a schema. Codex owns the design.

A proposal should pass all of these:

1. **Value.** It names one observed failure it prevents, how that is measured, and what result would remove it.
2. **Reuse.** It builds on the PR or issue, Git, `gae.yaml` and the Control Catalog. No new server, store or service.
3. **Authority.** Declaring a task grants nothing. Policy and trusted `main` still decide, and an agent cannot widen
   its own scope to pass a check.
4. **Failure.** A missing, malformed or stale contract has a defined result. It never turns a deny into an allow.
5. **Deterministic checks.** Every verified field is compared by code. Fields that need judgment are reported as
   unverified, not as passed.
6. **Cost.** A one-line fix needs no more than the PR description it already has.
7. **Scope.** Declared paths are compared with the changed paths of the exact reviewed head, renames included.
8. **Privacy.** Nothing in it requires a personal identifier, local path or raw session content in a public place.
9. **Compatibility.** Repositories that declare nothing behave as they do now.
