#!/usr/bin/env bash
# Check the ISO's own boot menus: that they carry the SuepOS look and no Debian
# branding. With SUEPOS_SHOTS=dir it also starts the ISO in a VM, once with UEFI
# and once with an old-style BIOS, and keeps a picture of each menu.
#
#     image/test-bootmenu.sh [path/to.iso]
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$REPO/image/vm-lib.sh"
ISO="${1:-$(newest_iso "$REPO")}"
[[ -f "$ISO" ]] || { echo "✗ No ISO found. Build one with image/build.sh" >&2; exit 1; }
TMP="$(mktemp -d)"
trap 'kill $(jobs -p) 2>/dev/null || true; chmod -R u+w "$TMP"; rm -rf "$TMP"' EXIT
FAILED=0
check() { if "${@:2}"; then echo "  ✓ $1"; else echo "  ✗ $1"; FAILED=1; fi; }
none() { ! grep -r -n -I -i "$@"; }

echo "■ Boot menus in $(basename "$ISO")"
xorriso -osirrox on -indev "$ISO" -extract /boot/grub "$TMP/grub" -extract /isolinux "$TMP/isolinux" >/dev/null 2>&1 || true   # the checks below say what is missing
check "UEFI menu uses the theme" grep -q "suepos/theme.txt" "$TMP/grub/theme.cfg"
check "and has all of it" test -s "$TMP/grub/suepos/theme.txt"
check "BIOS menu has its picture" test -s "$TMP/isolinux/splash.png"
check "no Debian in the UEFI menu" none --include='*.cfg' --include='*.txt' "debian" "$TMP/grub"
check "no Debian in the BIOS menu" none --include='*.cfg' "debian" "$TMP/isolinux"

if [[ -n "${SUEPOS_SHOTS:-}" ]]; then
  mkdir -p "$SUEPOS_SHOTS"
  look() { # look <name> <seconds> <qemu options...>
    timeout 90 qemu-system-x86_64 -enable-kvm -cpu host -m 2G -machine q35 -display none -vga virtio \
      -monitor "unix:$TMP/$1,server,nowait" -nic none -cdrom "$ISO" "${@:3}" </dev/null >/dev/null 2>&1 &
    sleep "$2"; "$REPO/image/vm-screen.py" "$TMP/$1" shot "$SUEPOS_SHOTS/menu-$1.png"
  }
  for fw in /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/qemu/ovmf-x86_64-4m-code.bin; do [[ -f "$fw" ]] && break; done
  look uefi 25 -drive "if=pflash,format=raw,readonly=on,file=$fw" & uefi=$!
  look bios 12 & bios=$!
  { wait "$uefi" && wait "$bios"; } || { echo "✗ Couldn't take the pictures"; FAILED=1; }
fi
exit "$FAILED"
