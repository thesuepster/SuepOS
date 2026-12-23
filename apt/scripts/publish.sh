#!/usr/bin/env bash
# Build, sign and upload the SuepOS APT repo (served at https://apt.suep.org).
# Run it on the Tachyon HOST (not inside the 📦 container):
#
#   spkg/build.sh; theme/build.sh          # first: build the packages
#   apt/scripts/publish.sh                 # build + sign + upload
#   apt/scripts/publish.sh --no-upload     # build + sign only
#
# Every .deb in out/debs/ goes in. To publish a change to a package, raise its
# version first (debian/changelog in its folder): a version that was published once is
# never replaced.
#
# reprepro and rclone run inside the suepos-build container; signing runs on the
# host with your normal gpg keyring, where the signing subkey lives.
set -euo pipefail

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
STATE="${SUEPOS_APT_STATE:-$HOME/.local/share/suepos/apt}"
REMOTE="${SUEPOS_R2_REMOTE:-suepos-r2:suepos-apt}"
PUB="$STATE/public"
BOX="${SUEPOS_BUILD_BOX:-suepos-build}"
KEYRING="$REPO/apt/keys/suepos-archive-keyring.gpg"

if [[ -n "${CONTAINER_ID:-}" || -f /run/.containerenv ]]; then
  echo "Run this on the host, not inside the container (signing uses your host gpg)."; exit 1
fi
[[ -f "$REPO/apt/keys/FINGERPRINT" ]] || { echo "No public key yet: run gen-signing-key.sh first"; exit 1; }
FPR="$(cat "$REPO/apt/keys/FINGERPRINT")"
box() { distrobox enter --root "$BOX" -- "$@"; }

echo "■ 1/4 Building the package lists (reprepro, in $BOX)"
mkdir -p "$STATE" "$PUB"
rp() { box reprepro --basedir "$STATE" --confdir "$REPO/apt/conf" --outdir "$PUB" "$@"; }
shopt -s nullglob
for deb in "$REPO"/out/debs/*.deb; do
  IFS=_ read -r name version _ <<< "$(basename "$deb" .deb)"
  if rp list andromeda "$name" | awk '{print $NF}' | grep -qxF "$version"; then
    echo "  $name $version is already in the repo"
  else
    rp --export=never includedeb andromeda "$deb"
    echo "  added $name $version"
  fi
done
rp export

echo "■ 2/4 Signing with your key (gpg may ask for your passphrase, possibly in a pop-up window)"
export GPG_TTY="$(tty 2>/dev/null || true)"
gpg-connect-agent updatestartuptty /bye >/dev/null 2>&1 || true
for d in "$PUB"/dists/*/; do
  rm -f "$d/InRelease" "$d/Release.gpg"
  gpg --yes --local-user "$FPR" --digest-algo SHA512 --clearsign -o "$d/InRelease" "$d/Release"
  gpg --yes --local-user "$FPR" --digest-algo SHA512 --armor --detach-sign -o "$d/Release.gpg" "$d/Release"
  gpgv --keyring "$KEYRING" "$d/InRelease" >/dev/null 2>&1 \
    || { echo "Signature check failed for $d"; exit 1; }
done
cp "$KEYRING" "$REPO/apt/keys/suepos-archive-keyring.asc" "$REPO/apt/suepos.sources" "$PUB/"
echo "  signed and verified: $(ls "$PUB/dists")"

[[ "${1:-}" == "--no-upload" ]] && exit 0

echo "■ 3/4 Uploading to R2 (rclone, in $BOX)"
# Package files first (cached forever), then the lists (cached 60 s), so a list
# never points at a file that isn't uploaded yet.
[[ -d "$PUB/pool" ]] && box rclone copy "$PUB/pool" "$REMOTE/pool" \
  --header-upload "Cache-Control: public, max-age=31536000, immutable"
box rclone copy "$PUB" "$REMOTE" --exclude "pool/**" --exclude "dists/**" \
  --header-upload "Cache-Control: public, max-age=3600"
box rclone sync "$PUB/dists" "$REMOTE/dists" \
  --header-upload "Cache-Control: public, max-age=60"
[[ -d "$PUB/pool" ]] && box rclone sync "$PUB/pool" "$REMOTE/pool" \
  --header-upload "Cache-Control: public, max-age=31536000, immutable"

echo "■ 4/4 Done → https://apt.suep.org/dists/$(ls "$PUB/dists" | head -1)/InRelease"
