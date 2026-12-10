#!/bin/sh
# Builds release binaries into dist/ with checksums. The release workflow runs exactly this script, so
# what you test locally is what CI publishes.   Usage: scripts/release-build.sh v1.2.3 [os/arch ...]
set -eu
version=${1:?usage: release-build.sh vX.Y.Z [os/arch ...]}
case $version in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "version must look like v1.2.3, got: $version" >&2; exit 2;; esac
shift
[ $# -gt 0 ] || set -- linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

root=$(cd "$(dirname "$0")/.." && pwd)
dist=${GAE_DIST:-$root/dist}
rm -rf "$dist"; mkdir -p "$dist"
cd "$root"

for target in "$@"; do
	os=${target%/*}; arch=${target#*/}
	ext=""; [ "$os" = windows ] && ext=".exe"
	out="$dist/gae_${version}_${os}_${arch}${ext}"
	# CGO off, trimmed paths, no VCS stamping and a fixed ldflags set: the same source and Go toolchain
	# produce the same bytes, so a rebuild can be compared with what was published.
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
		go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$version" -o "$out" ./cmd/gae
	echo "built $(basename "$out")"
done

cd "$dist"
if command -v sha256sum >/dev/null 2>&1; then sum="sha256sum"; else sum="shasum -a 256"; fi
$sum gae_* > SHA256SUMS
echo "wrote $dist/SHA256SUMS"
