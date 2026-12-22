#!/usr/bin/env bash
# Build the spkg .deb into out/debs/.
#
# Run it on the Tachyon host or inside the build box. On the host it re-runs
# itself inside the distrobox `suepos-build`, like image/build.sh. Needs only
# Debian 13: there are no Go dependencies to download.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BOX="${SUEPOS_BUILD_BOX:-suepos-build}"

if ! grep -q '^ID=debian' /etc/os-release; then
  echo "■ Entering the build box ($BOX)…"
  exec distrobox enter --root "$BOX" -- bash "$REPO/spkg/build.sh"
fi

need=()
for p in golang-go debhelper dpkg-dev; do
  dpkg-query -W -f='${db:Status-Abbrev}' "$p" 2>/dev/null | grep -q '^ii' || need+=("$p")
done
if [[ ${#need[@]} -gt 0 ]]; then
  echo "■ Installing build tools in the box: ${need[*]}"
  sudo apt-get update -qq
  sudo apt-get install -y -qq --no-install-recommends "${need[@]}" >/dev/null
fi

VERSION="$(cd "$REPO/spkg" && dpkg-parsechangelog -S Version)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cp -r "$REPO/spkg" "$TMP/spkg"
echo "■ Building and testing spkg $VERSION"
( cd "$TMP/spkg" && dpkg-buildpackage -b -us -uc ) > "$TMP/log" 2>&1 \
  || { tail -40 "$TMP/log" >&2; echo "✗ spkg didn't build" >&2; exit 1; }

mkdir -p "$REPO/out/debs"
rm -f "$REPO"/out/debs/spkg_*.deb
cp "$TMP/spkg_${VERSION}_amd64.deb" "$REPO/out/debs/"
echo "■ Done: out/debs/spkg_${VERSION}_amd64.deb"
