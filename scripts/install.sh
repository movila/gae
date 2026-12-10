#!/bin/sh
# Installs a pinned gae release after verifying it. Nothing is made executable or moved into place until
# BOTH checks pass:
#   1. the file's SHA-256 equals the digest you pinned (exact bytes), and
#   2. GitHub's build-provenance attestation shows it was built by this repository's release workflow
#      from the tag you asked for (origin), via `gh attestation verify`.
#
# Usage: install.sh --repo OWNER/REPO --version vX.Y.Z --sha256 HEX [--dest DIR]
# Copy this script into your repository (e.g. .github/gae/install.sh) and protect it with CODEOWNERS:
# an installer fetched from the network at run time would be an unverified step in front of the verified ones.
set -eu

repo=""; version=""; sha=""; dest="${HOME:-.}/.local/bin"
while [ $# -gt 0 ]; do
	case $1 in
		--repo) repo=$2; shift 2;;
		--version) version=$2; shift 2;;
		--sha256) sha=$2; shift 2;;
		--dest) dest=$2; shift 2;;
		*) echo "unknown argument: $1" >&2; exit 2;;
	esac
done
die() { echo "install: $*" >&2; exit 1; }

# Validate everything that ends up in a URL, a path or a command line.
# GitHub owners are alphanumeric/hyphen and cannot start with a dot; repo names cannot be "." or "..".
printf '%s' "$repo" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*$' || die "--repo must be OWNER/REPO"
printf '%s' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || die "--version must look like v1.2.3 (no 'latest', no branches)"
printf '%s' "$sha" | grep -Eq '^[0-9a-fA-F]{64}$' || die "--sha256 is required: pin the digest of your platform's asset"
command -v gh >/dev/null 2>&1 || die "gh (GitHub CLI) is required to verify provenance"

case $(uname -s) in Linux) os=linux;; Darwin) os=darwin;; *) die "unsupported OS $(uname -s)";; esac
case $(uname -m) in x86_64|amd64) arch=amd64;; arm64|aarch64) arch=arm64;; *) die "unsupported CPU $(uname -m)";; esac
asset="gae_${version}_${os}_${arch}"
base=${GAE_RELEASE_BASE:-https://github.com/$repo/releases/download/$version}

work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
curl -fsSL "$base/$asset" -o "$work/$asset" || die "download failed: $base/$asset"

if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$work/$asset" | cut -d' ' -f1); else got=$(shasum -a 256 "$work/$asset" | cut -d' ' -f1); fi
want=$(printf '%s' "$sha" | tr 'A-F' 'a-f')
[ "$got" = "$want" ] || die "SHA-256 mismatch for $asset: pinned $want, downloaded $got"

gh attestation verify "$work/$asset" \
	--repo "$repo" \
	--signer-workflow "$repo/.github/workflows/release.yml" \
	--source-ref "refs/tags/$version" \
	--deny-self-hosted-runners >/dev/null || die "provenance verification failed for $asset"

chmod +x "$work/$asset"
[ "$("$work/$asset" version)" = "$version" ] || die "binary reports a different version than $version"
mkdir -p "$dest"
mv "$work/$asset" "$dest/gae"
echo "installed gae $version (sha256 $got) to $dest/gae"
