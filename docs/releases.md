# Releases: installing gae pinned and verified

Part of the [GAE documentation](../README.md#documentation). Moved from the README unchanged except for heading levels and link paths.

The gate judges pull requests, so a PR must not be able to weaken the gate that judges it. That means installing a
released binary, never building from the PR's source or fetching "latest".

**Publishing** (`.github/workflows/release.yml`, on a `vX.Y.Z` tag): runs the tests, builds with `scripts/release-build.sh`
(five platforms, `CGO_ENABLED=0 -trimpath`), writes `SHA256SUMS`, and attaches a GitHub **build-provenance attestation**
(Sigstore-backed) to every binary and the checksum file. Builds are reproducible for a given source and Go toolchain
(two builds, and a build from a copy in another directory, produced identical checksums).

**Installing** (`scripts/install.sh`, vendored into your repo at `.github/gae/install.sh` and protected by CODEOWNERS):

```bash
.github/gae/install.sh --repo movila/gae --version v0.1.0 --sha256 <digest from the release's SHA256SUMS>
```

Nothing becomes executable until **both** checks pass, in this order:

1. the downloaded file's SHA-256 equals the digest you pinned, so you get exactly the bytes you reviewed;
2. `gh attestation verify` confirms it was built by `movila/gae`'s `release.yml`, from `refs/tags/<version>`, on a
   GitHub-hosted runner (`--deny-self-hosted-runners`), so you know where those bytes came from.

It then checks that the binary reports the version you asked for. The version must be an exact `vX.Y.Z`, the repo must be
a valid `OWNER/REPO` (path tricks such as `../x` are rejected), and the digest pin is mandatory. A missing `gh`, digest
mismatch or provenance failure leaves nothing installed. `scripts/install_test.sh` covers all of these.

**Tested here:** the build script, reproducibility, and every branch of the installer, with a stand-in `gh` so the
arguments it receives are asserted. **Not tested here:** the release workflow on GitHub, `attest-build-provenance`, and a real
`gh attestation verify`, because they need a published repository, tag and release. Treat the first real release as the test
of that path, and run `gh attestation verify` by hand once before relying on it.

Before the first release:
- Fill in the pinned digest: `GAE_SHA256` in the gate workflow comes from the first release's `SHA256SUMS`.
- Pin every `uses:` in the workflows to a full commit SHA. Tags can be moved; I did not look SHAs up offline.
  `attest-build-provenance` v4 is documented as a wrapper over `actions/attest`; confirm the current recommendation.
- Protect `.github/workflows/release.yml` and require reviews for tag creation (a tag ruleset), since whoever can push a
  matching tag can publish a release that passes provenance checks for this repository.

Provenance proves *which workflow built the bytes*, not that the source was reviewed or free of defects.
