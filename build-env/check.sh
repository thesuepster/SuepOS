#!/usr/bin/env bash
# Run inside the build container to confirm it is a working Debian 13 build host.
set -uo pipefail
ok=0
pass() { printf '  \e[33m■\e[0m %s\n' "$1"; }
fail() { printf '  \e[31m✗\e[0m %s\n' "$1"; ok=1; }

echo "■ SuepOS build environment"
. /etc/os-release
[[ "${VERSION_CODENAME:-}" == "trixie" ]] && pass "Debian ${VERSION_ID} (${VERSION_CODENAME})" || fail "Not Debian trixie (${PRETTY_NAME:-unknown})"
[[ "$(id -u)" == 0 ]] || sudo -n true 2>/dev/null && pass "root available" || fail "no root (use distrobox enter --root)"
for t in lb debootstrap xorriso mksquashfs reprepro gpg rclone dpkg-deb; do
  command -v "$t" >/dev/null && pass "$t" || fail "$t missing"
done
# debootstrap needs to be able to mount proc inside a chroot
tmp=$(mktemp -d); mkdir -p "$tmp/proc"
if sudo mount -t proc proc "$tmp/proc" 2>/dev/null; then sudo umount "$tmp/proc"; pass "can mount proc (chroot builds will work)"
else fail "cannot mount proc: container is not privileged enough, use the VM fallback"; fi
rmdir "$tmp/proc" "$tmp"
exit $ok
