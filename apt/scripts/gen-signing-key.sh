#!/usr/bin/env bash
# Generate the SuepOS archive signing key. Run this YOURSELF, in your own
# terminal on the Tachyon, with an offline USB stick mounted.
#
#   apt/scripts/gen-signing-key.sh /run/media/$USER/SUEPKEYS
#
# What it makes:
#   - A primary key (certify only, ed25519, 10 years). Its secret part goes
#     ONLY to the USB stick, together with a revocation certificate.
#   - A signing subkey (ed25519, 2 years). Its secret part goes to the USB stick
#     and into ~/.local/share/suepos/gnupg, the keyring publish.sh signs with.
#   - The public key, written into apt/keys/ in this repo (safe to commit).
#
# Nothing secret is ever written inside the repository.
set -euo pipefail

USB="${1:?usage: $0 /path/to/offline/usb}"
[[ -d "$USB" && -w "$USB" ]] || { echo "$USB is not a writable directory"; exit 1; }

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
KEYS="$REPO/apt/keys"
SIGNHOME="${SUEPOS_GNUPGHOME:-$HOME/.local/share/suepos/gnupg}"
NAME_UID="SuepOS Archive Signing Key <apt@suep.org>"

if [[ -e "$SIGNHOME/pubring.kbx" ]]; then
  echo "$SIGNHOME already has a keyring. Refusing to overwrite it."; exit 1
fi

# Generate in a throwaway keyring in RAM so the primary secret never touches the disk.
WORK="$(mktemp -d -p /dev/shm suepos-gpg.XXXXXX)"
cleanup() { gpgconf --homedir "$WORK" --kill gpg-agent 2>/dev/null || true; rm -rf "$WORK"; }
trap cleanup EXIT
chmod 700 "$WORK"
export GNUPGHOME="$WORK"

echo "■ Generating the primary key. gpg will ask for a passphrase: pick a strong one and"
echo "  store it somewhere safe (password manager). You'll need it to sign repo updates."
gpg --quick-generate-key "$NAME_UID" ed25519 cert 10y
FPR="$(gpg --list-keys --with-colons "$NAME_UID" | awk -F: '/^fpr:/ {print $10; exit}')"

echo "■ Adding the signing subkey"
gpg --quick-add-key "$FPR" ed25519 sign 2y

DATE="$(date +%Y%m%d)"
OUT="$USB/suepos-archive-key-$DATE"
mkdir -p "$OUT"
gpg --armor --export-secret-keys    "$FPR" > "$OUT/primary-and-subkeys.secret.asc"
gpg --armor --export-secret-subkeys "$FPR" > "$OUT/signing-subkey-only.secret.asc"
cp "$WORK/openpgp-revocs.d/$FPR.rev"         "$OUT/revocation-certificate.rev"
gpg --armor --export "$FPR"                > "$OUT/suepos-archive-keyring.asc"
echo "$FPR"                                > "$OUT/FINGERPRINT"
sync

# Public key into the repo
gpg --export "$FPR"         > "$KEYS/suepos-archive-keyring.gpg"
gpg --armor --export "$FPR" > "$KEYS/suepos-archive-keyring.asc"
echo "$FPR"                 > "$KEYS/FINGERPRINT"

# Day-to-day signing keyring: subkey secret only (the primary shows as "sec#")
mkdir -p "$SIGNHOME"; chmod 700 "$SIGNHOME"
# Plain pubring.kbx, no keyboxd: Tumbleweed's newer gpg would otherwise switch this
# keyring to keyboxd, which Debian's gpg in the build container can't read.
echo "# no use-keyboxd: keep pubring.kbx readable by every gpg version" > "$SIGNHOME/common.conf"
# A non-default homedir needs its own agent socket dir under /run/user, or gpg
# fails with "error sending to agent: No such file or directory".
gpgconf --homedir "$SIGNHOME" --create-socketdir 2>/dev/null || true
gpg --homedir "$SIGNHOME" --import "$OUT/signing-subkey-only.secret.asc"   # not --batch: newer gpg may need your passphrase here
gpg --homedir "$SIGNHOME" --list-secret-keys "$FPR" | grep -q "^ssb " || { echo "Signing subkey did not import into $SIGNHOME"; exit 1; }
gpg --homedir "$SIGNHOME" --batch --import-ownertrust <<<"$FPR:6:"

echo
echo "■ Done"
echo "  Fingerprint:  $FPR"
echo "  Offline copy: $OUT   (make a second copy, then unplug the stick)"
echo "  Signing ring: $SIGNHOME"
echo "  Public key:   $KEYS/suepos-archive-keyring.{gpg,asc}"
echo
gpg --homedir "$SIGNHOME" --list-secret-keys "$FPR"
echo "The line above should start with 'sec#', meaning the primary secret is NOT on this machine."
