#!/usr/bin/env bash
# Build the SuepOS live ISO described by suepos.toml.
#
# Run from the repo, on the Tachyon host or inside the build box:
#     image/build.sh            # uses ./suepos.toml
#     image/build.sh other.toml
#
# On the host it re-runs itself inside the rootful distrobox `suepos-build`,
# because live-build needs Debian and real root. The finished ISO is copied to
# out/ in the repo (gitignored). live-build's work tree and package cache live
# in ~/.cache/suepos/build, outside git, and the cache makes rebuilds faster.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOML="$(realpath "${1:-$REPO/suepos.toml}")"
BOX="${SUEPOS_BUILD_BOX:-suepos-build}"

if [[ ! -e /run/.containerenv ]]; then
  echo "■ Entering the build box ($BOX)…"
  exec distrobox enter --root "$BOX" -- bash "$REPO/image/build.sh" "$TOML"
fi

. /etc/os-release
[[ "${VERSION_CODENAME:-}" == trixie ]] || { echo "✗ Not in Debian trixie: $PRETTY_NAME" >&2; exit 1; }
sudo -n true 2>/dev/null || { echo "✗ sudo doesn't work in this box (see docs/stage-1-build.md)" >&2; exit 1; }

WORK="${SUEPOS_WORK:-$HOME/.cache/suepos/build}"

# debootstrap creates device files, which a 'nodev' mount forbids. If the shared
# home is mounted that way inside the box, build in the box's own disk instead.
if findmnt -no OPTIONS --target "$(dirname "$WORK")" 2>/dev/null | grep -qw nodev; then
  WORK="/var/tmp/suepos-build"
  echo "■ Home is mounted nodev in the box; building in $WORK instead"
fi

"$REPO/spkg/build.sh"
"$REPO/theme/build.sh"

sudo mkdir -p "$WORK"
cd "$WORK"

echo "■ Cleaning the previous build (the package cache is kept)"
[[ -x auto/clean ]] && sudo lb clean
sudo rm -rf config auto

echo "■ Generating the live-build config from $(basename "$TOML")"
NAME="$(sudo python3 -B "$REPO/image/generate.py" "$TOML" "$WORK")"
sudo mkdir -p config/packages.chroot
sudo cp "$REPO"/out/debs/*.deb config/packages.chroot/
sudo lb config

echo "■ Building $NAME (the first build downloads ~1 GB and takes a while)"
sudo lb build

ISO="$(ls -t "$WORK"/"$NAME"*.iso 2>/dev/null | head -n1 || true)"
[[ -n "$ISO" ]] || { echo "✗ No ISO was produced. See $WORK/build.log" >&2; exit 1; }

mkdir -p "$REPO/out"
cp "$ISO" "$REPO/out/$NAME-amd64.iso"
sudo chown "$(id -u):$(id -g)" "$REPO/out/$NAME-amd64.iso"
( cd "$REPO/out" && sha256sum "$NAME-amd64.iso" > "$NAME-amd64.iso.sha256" )
# The list of every package in the image, handy for trimming.
PKGS="$(ls -t "$WORK"/"$NAME"*.packages 2>/dev/null | head -n1 || true)"
[[ -n "$PKGS" ]] && cp "$PKGS" "$REPO/out/$NAME-amd64.packages" && sudo chown "$(id -u):$(id -g)" "$REPO/out/$NAME-amd64.packages"
echo
echo "■ Done: out/$NAME-amd64.iso ($(du -h "$REPO/out/$NAME-amd64.iso" | cut -f1))"
[[ -f "$REPO/out/$NAME-amd64.packages" ]] && echo "  $(wc -l < "$REPO/out/$NAME-amd64.packages") packages, listed in out/$NAME-amd64.packages"
echo "  Try it live:      image/run-vm.sh"
echo "  Install it:       image/run-vm.sh --install"
