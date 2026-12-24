#!/usr/bin/env bash
# Build the suepos-theme .deb into out/debs/, and the pictures the image itself
# needs (installer, live boot menu) into out/theme-art/.
#
# Run it on the Tachyon host or inside the build box, like spkg/build.sh. Does
# nothing if the theme hasn't changed since the last time; --force builds anyway.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BOX="${SUEPOS_BUILD_BOX:-suepos-build}"

if ! grep -qE '^ID=(debian|ubuntu)$' /etc/os-release; then
  echo "■ Entering the build box ($BOX)…"
  exec distrobox enter --root "$BOX" -- bash "$REPO/theme/build.sh" "$@"
fi

need=()
for p in breeze-icon-theme build-essential debhelper dpkg-dev grub-common python3-numpy python3-pil qt6-shader-baker vorbis-tools; do
  dpkg-query -W -f='${db:Status-Abbrev}' "$p" 2>/dev/null | grep -q '^ii' || need+=("$p")
done
if [[ ${#need[@]} -gt 0 ]]; then
  echo "■ Installing build tools in the box: ${need[*]}"
  sudo apt-get update -qq
  sudo apt-get install -y -qq --no-install-recommends "${need[@]}" >/dev/null
fi

VERSION="$(cd "$REPO/theme" && dpkg-parsechangelog -S Version)"
DEB="$REPO/out/debs/suepos-theme_${VERSION}_all.deb"
ART="$REPO/out/theme-art"
STAMP="$( (cd "$REPO/theme" && find . -type f -not -path '*/__pycache__/*' -print0 | LC_ALL=C sort -z | xargs -0 sha256sum; grep -E '^(version|codename) ' "$REPO/suepos.toml") | sha256sum | cut -d' ' -f1)"
if [[ "${1:-}" != --force && -f "$DEB" && "$(cat "$ART/stamp" 2>/dev/null)" == "$STAMP" ]]; then
  echo "■ suepos-theme $VERSION is up to date"
  exit 0
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cp -r "$REPO/theme" "$TMP/theme"
cp "$REPO/suepos.toml" "$TMP/"

echo "■ Drawing the pictures and making the sounds (a minute or two)"
cd "$TMP/theme"
pids=()
for part in wallpapers login splash "grub installer logo"; do
  python3 -B render/art.py debian/art $part & pids+=($!)
done
python3 -B render/sounds.py debian/art/sounds & pids+=($!)
python3 -B render/icons.py debian/art/icons & pids+=($!)
for pid in "${pids[@]}"; do wait "$pid" || { echo "✗ A picture or sound couldn't be made" >&2; exit 1; }; done

echo "■ Building suepos-theme $VERSION"
dpkg-buildpackage -b -us -uc > "$TMP/log" 2>&1 \
  || { tail -40 "$TMP/log" >&2; echo "✗ suepos-theme didn't build" >&2; exit 1; }

mkdir -p "$REPO/out/debs"
rm -rf "$ART" "$REPO"/out/debs/suepos-theme_*.deb
mkdir -p "$ART"
cp -r debian/art/installer debian/art/grub "$ART/"
cp "$TMP/$(basename "$DEB")" "$DEB"
echo "$STAMP" > "$ART/stamp"
echo "■ Done: out/debs/$(basename "$DEB")"
