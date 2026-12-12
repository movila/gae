# Releases: installing gae pinned and verified

Part of the [GAE documentation](../README.md#documentation).

Workflows that install GAE should use an exact release version and a verified digest. This repository's
[protected PR gate](pr-gate.md) builds GAE from protected `main`.

On an existing `vX.Y.Z` tag, [the release workflow](../.github/workflows/release.yml) tests and builds five binaries,
attests each binary and `SHA256SUMS`, and uploads them to a draft release.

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

## Verify the first release

1. Review the workflow through protected `main` and restrict release-tag creation, updates and deletion. Tag the
   reviewed commit after CI passes. Confirm that the remote tag and the release run both resolve to that commit.
2. Download the draft's five binaries and `SHA256SUMS` into an empty directory. Verify provenance for all six files
   using the repository, workflow, tag, and reviewed source commit. Use the verified manifest to check each binary's
   digest. Run the following in the download directory with `release_commit` set to the reviewed full commit SHA.

   ```sh
   set -eu
   release_tag=v0.1.0
   for asset in SHA256SUMS gae_"$release_tag"_*; do
     gh attestation verify "$asset" --repo movila/gae \
       --signer-workflow movila/gae/.github/workflows/release.yml \
       --source-ref "refs/tags/$release_tag" --source-digest "$release_commit" \
       --deny-self-hosted-runners
   done
   shasum -a 256 -c SHA256SUMS
   ```

3. Publish the draft after verification passes. Test the public download using the reviewed installer and an empty
   destination on macOS ARM64 and Linux AMD64. Confirm `gae version` and evaluate a sample action. Repeat with a
   wrong digest and confirm the destination stays empty. Verify Windows provenance and checksum in step 2.

Local verification covers reproducible builds and installer tests with a stand-in `gh`. The first tagged run and
public install will exercise GitHub's release and provenance services.

Provenance proves *which workflow built the bytes*, not that the source was reviewed or free of defects.
