# 0007. Install gae from a pinned, verified release, never from the pull request

Status: Accepted · Date: 2026-12-10

## Context
The gate judges pull requests. If it were built from the PR's own source, or fetched as "latest", a PR could weaken the
gate that judges it.

## Decision
- Releases are built by one workflow (`release.yml`) using `scripts/release-build.sh`, which is reproducible for a given
  source and Go toolchain, and carry a GitHub build-provenance attestation.
- The installer makes nothing executable until two checks pass: the file's SHA-256 equals a digest the consumer pinned
  (exact bytes), and `gh attestation verify` shows it was built by this repository's release workflow from the requested
  tag on a GitHub-hosted runner (origin). It then checks the binary reports the requested version.
- The installer is vendored into the consuming repository and protected there, so there is no unverified fetch in front of
  the verified ones. Versions must be exact `vX.Y.Z`; the digest pin is mandatory.

## Consequences
- Provenance shows which workflow built the bytes, not that the source was reviewed or free of defects.
- Whoever can push a matching tag can publish a release that passes the provenance check, so tag creation needs a ruleset.
- Tested locally: the build, reproducibility and every installer branch (with a stand-in `gh`). **Not tested:** the release
  workflow and a real `gh attestation verify`, which need a published release.
- Workflow actions are still referenced by tag and should be pinned to commit SHAs before the first release.
