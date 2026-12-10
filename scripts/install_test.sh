#!/bin/sh
# Tests install.sh against a locally built release, with a stand-in `gh` so the provenance step is observable.
# (A real `gh attestation verify` needs a published release; that step is NOT exercised here.)
set -u
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fail=0; ok() { echo "ok   $1"; }; bad() { echo "FAIL $1"; fail=1; }

GAE_DIST="$tmp/dist" "$root/scripts/release-build.sh" v9.9.9 "$(go env GOOS)/$(go env GOARCH)" >/dev/null
asset=$(ls "$tmp/dist" | grep '^gae_v9.9.9_' | head -1)
sha=$(cut -d' ' -f1 < "$tmp/dist/SHA256SUMS" | head -1)
export GAE_RELEASE_BASE="file://$tmp/dist"

mkdir -p "$tmp/bin"
fakegh() { # $1 = exit code
	printf '#!/bin/sh\necho "$@" >> "%s/gh.args"\nexit %s\n' "$tmp" "$1" > "$tmp/bin/gh"; chmod +x "$tmp/bin/gh"; : > "$tmp/gh.args"
}
run() { PATH="$tmp/bin:$PATH" "$root/scripts/install.sh" "$@" >"$tmp/out" 2>&1; }
SYS=/usr/bin:/bin

fakegh 0; rm -rf "$tmp/d1"
run --repo acme/gae --version v9.9.9 --sha256 "$sha" --dest "$tmp/d1" && [ -x "$tmp/d1/gae" ] && ok "valid install" || { bad "valid install"; cat "$tmp/out"; }
grep -q -- "--repo acme/gae" "$tmp/gh.args" && grep -q -- "--signer-workflow acme/gae/.github/workflows/release.yml" "$tmp/gh.args" \
 && grep -q -- "--source-ref refs/tags/v9.9.9" "$tmp/gh.args" && grep -q -- "--deny-self-hosted-runners" "$tmp/gh.args" && ok "provenance pinned to repo, workflow, tag" || bad "gh arguments: $(cat "$tmp/gh.args")"
"$tmp/d1/gae" version | grep -qx v9.9.9 && ok "binary reports its version" || bad "version"

fakegh 0; rm -rf "$tmp/d2"
run --repo acme/gae --version v9.9.9 --sha256 0000000000000000000000000000000000000000000000000000000000000000 --dest "$tmp/d2"
[ $? -ne 0 ] && [ ! -e "$tmp/d2/gae" ] && grep -q mismatch "$tmp/out" && ok "wrong digest rejected" || bad "wrong digest"
[ ! -s "$tmp/gh.args" ] && ok "digest checked before provenance" || bad "gh called despite digest mismatch"

fakegh 1; rm -rf "$tmp/d3"
run --repo acme/gae --version v9.9.9 --sha256 "$sha" --dest "$tmp/d3"
[ $? -ne 0 ] && [ ! -e "$tmp/d3/gae" ] && grep -q "provenance verification failed" "$tmp/out" && ok "failed provenance blocks install" || bad "provenance failure"

rm -f "$tmp/bin/gh"; rm -rf "$tmp/d4"
PATH="$SYS" "$root/scripts/install.sh" --repo acme/gae --version v9.9.9 --sha256 "$sha" --dest "$tmp/d4" >"$tmp/out" 2>&1
[ $? -ne 0 ] && [ ! -e "$tmp/d4/gae" ] && ok "missing gh fails closed" || bad "missing gh"

fakegh 0
for args in "--version latest" "--version v1.2" "--version ../v9.9.9" "--repo a/b/c" "--repo ../x" "--repo ./x" "--repo acme/.." "--repo acme/." "--repo -x/y"; do
	rm -rf "$tmp/d5"
	# shellcheck disable=SC2086
	run --repo acme/gae --version v9.9.9 --sha256 "$sha" --dest "$tmp/d5" $args
	[ $? -ne 0 ] && [ ! -e "$tmp/d5/gae" ] && ok "rejected: $args" || bad "accepted: $args"
done
run --repo acme/gae --version v9.9.9 --dest "$tmp/d5"
[ $? -ne 0 ] && ok "digest pin is mandatory" || bad "digest pin optional"
exit $fail
