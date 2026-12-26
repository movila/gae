# Releases

Part of the [GAE documentation](../README.md#documentation). The release workflow builds five binaries for the
reviewed tag, attests those binaries and `SHA256SUMS`, and stages a draft. GAE's own
[protected PR gate](pr-gate.md) builds from protected `main`.

## Install a pinned release

Use `scripts/install.sh` from a reviewed GAE checkout, with GitHub CLI on `PATH`. Run the installer from that
checkout and choose an explicit destination. Install from the public release after reviewing its version and
platform-specific digest. The following example pins `v0.1.2` for macOS ARM64. Use the matching asset name
for your platform and the reviewed source commit for your release.

```sh
set -eu
release_tag=v0.1.2
release_commit=9ae3ae46b8e7dca08ea4fd70f0df00de85f61ad6
asset="gae_${release_tag}_darwin_arm64"
manifest_dir=$(mktemp -d)
gh release download "$release_tag" --repo movila/gae --pattern SHA256SUMS --dir "$manifest_dir"
gh attestation verify "$manifest_dir/SHA256SUMS" --repo movila/gae \
  --signer-workflow movila/gae/.github/workflows/release.yml \
  --source-ref "refs/tags/$release_tag" --source-digest "$release_commit" \
  --deny-self-hosted-runners
digest=$(awk -v asset="$asset" '$2 == asset { print $1 }' "$manifest_dir/SHA256SUMS")
scripts/install.sh --repo movila/gae --version "$release_tag" --sha256 "$digest" --dest "$HOME/.local/bin"
"$HOME/.local/bin/gae" version
```

Add the destination to `PATH` before running the quickstart. The installer verifies the pinned checksum, GitHub
build provenance, and the binary's reported version before placing it in the destination. Its default destination
is `$HOME/.local/bin`. It supports macOS and Linux on AMD64 and ARM64. For the Windows binary, verify the
artifact's checksum and provenance before installing it manually.

## Verify a release

1. Confirm the release workflow and its action pins are reviewed on protected `main`. Check the active tag
   protections and successful CI on the exact release commit. The maintainer authorizes tag creation. Confirm the
   remote tag and the release workflow run both resolve to that commit.
2. Review the generated notes against the merged diff. Download the draft's five binaries and `SHA256SUMS` in an
   empty directory. Set `release_tag` and `release_commit` to the reviewed tag and full SHA, then verify each
   artifact before publishing.

   ```sh
   set -eu
   for asset in SHA256SUMS gae_"$release_tag"_*; do
     gh attestation verify "$asset" --repo movila/gae \
       --signer-workflow movila/gae/.github/workflows/release.yml \
       --source-ref "refs/tags/$release_tag" --source-digest "$release_commit" \
       --deny-self-hosted-runners
   done
   shasum -a 256 -c SHA256SUMS
   ```

3. Publish after the draft checks pass. Use an empty install destination on macOS ARM64 and Linux AMD64. Check
   `gae version`, evaluate a sample action, and run `gae doctor` in a disposable Git checkout. Repeat with a wrong
   digest and confirm that the empty destination remains empty. For Windows, record the checksum and provenance
   check from step 2.
4. Record the reviewed SHA, test run, release run and clean-install results. Report the platforms and live
   behaviors still untested.

A local build using `scripts/release-build.sh` checks compilation and checksums before tagging. GitHub build
provenance is available from the tagged workflow and identifies the workflow and revision that built the artifact.

## Compatibility

`v0.1.2` predates whole-file validation and `gae doctor --task-context`. A binary containing whole-file
validation can report an error for an unknown key, duplicate key, wrong type, or unsupported value in an existing
`gae.yaml`. Review the exact YAML path reported by `gae doctor`. Valid legacy configurations remain supported, and
the hook and CI configuration loader retains its existing behavior. The Task Contract report is opt-in.
