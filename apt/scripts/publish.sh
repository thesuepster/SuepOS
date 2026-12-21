#!/usr/bin/env bash
# Export (sign) the SuepOS APT repo and upload it to R2 (served at apt.suep.org).
# Run it from the host or the container: it hops into suepos-build by itself.
#
#   apt/scripts/publish.sh                 # export + upload
#   apt/scripts/publish.sh --no-upload     # export only
set -euo pipefail
ARGS=("$@")
. "$(dirname "$0")/_inbox.sh"; suepos_inbox reprepro gpg gpgv rclone

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
STATE="${SUEPOS_APT_STATE:-$HOME/.local/share/suepos/apt}"
export GNUPGHOME="${SUEPOS_GNUPGHOME:-$HOME/.local/share/suepos/gnupg}"
export GPG_TTY="$(tty 2>/dev/null || true)"
gpgconf --homedir "$GNUPGHOME" --create-socketdir 2>/dev/null || true
REMOTE="${SUEPOS_R2_REMOTE:-suepos-r2:suepos-apt}"
PUB="$STATE/public"

[[ -f "$REPO/apt/keys/FINGERPRINT" ]] || { echo "No public key yet: run gen-signing-key.sh first"; exit 1; }
mkdir -p "$STATE" "$PUB"
RR=(reprepro --basedir "$STATE" --confdir "$REPO/apt/conf" --outdir "$PUB")

"${RR[@]}" export
cp "$REPO/apt/keys/suepos-archive-keyring.gpg" "$REPO/apt/keys/suepos-archive-keyring.asc" "$PUB/"
cp "$REPO/apt/suepos.sources" "$PUB/"

# Check our own signature before anything goes out
for d in "$PUB"/dists/*/; do
  gpgv --keyring "$REPO/apt/keys/suepos-archive-keyring.gpg" "$d/InRelease" >/dev/null 2>&1 \
    || { echo "Signature check failed for $d"; exit 1; }
done
echo "■ Signed and verified: $(ls "$PUB/dists")"

[[ "${1:-}" == "--no-upload" ]] && exit 0

# Pool first (immutable), then indexes (short cache), so clients never see an
# index pointing at a file that isn't uploaded yet.
[[ -d "$PUB/pool" ]] && rclone copy "$PUB/pool" "$REMOTE/pool" \
  --header-upload "Cache-Control: public, max-age=31536000, immutable"
rclone copy "$PUB" "$REMOTE" --exclude "pool/**" --exclude "dists/**" \
  --header-upload "Cache-Control: public, max-age=3600"
rclone sync "$PUB/dists" "$REMOTE/dists" \
  --header-upload "Cache-Control: public, max-age=60"
[[ -d "$PUB/pool" ]] && rclone sync "$PUB/pool" "$REMOTE/pool" \
  --header-upload "Cache-Control: public, max-age=31536000, immutable"
echo "■ Uploaded to $REMOTE → https://apt.suep.org"
