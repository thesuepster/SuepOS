#!/usr/bin/env bash
# Boot a SuepOS ISO in a throwaway QEMU/KVM VM on the Tachyon host.
#
#     image/run-vm.sh                 # newest ISO in out/, UEFI boot
#     image/run-vm.sh --bios          # same, legacy BIOS boot
#     image/run-vm.sh path/to.iso
#
# Needs: sudo zypper install qemu-x86 qemu-ovmf-x86_64
# Nothing is written to disk; closing the window throws the VM away.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FIRMWARE=uefi ISO=""
for a in "$@"; do
  case "$a" in
    --bios) FIRMWARE=bios ;;
    --uefi) FIRMWARE=uefi ;;
    *) ISO="$a" ;;
  esac
done
[[ -n "$ISO" ]] || ISO="$(ls -t "$REPO"/out/*.iso 2>/dev/null | head -n1 || true)"
[[ -f "$ISO" ]] || { echo "✗ No ISO found. Build one with image/build.sh" >&2; exit 1; }
command -v qemu-system-x86_64 >/dev/null || { echo "✗ QEMU missing: sudo zypper install qemu-x86 qemu-ovmf-x86_64" >&2; exit 1; }
[[ -w /dev/kvm ]] || echo "! /dev/kvm isn't writable for you; the VM will be very slow (add yourself to the kvm group)"

ARGS=(-enable-kvm -cpu host -smp 4 -m 4G
      -machine q35 -device virtio-vga -display gtk
      -nic user,model=virtio-net-pci
      -drive "file=$ISO,media=cdrom,readonly=on" -boot d)

if [[ $FIRMWARE == uefi ]]; then
  CODE=""
  for f in /usr/share/qemu/ovmf-x86_64-code.bin /usr/share/qemu/ovmf-x86_64.bin \
           /usr/share/OVMF/OVMF_CODE.fd /usr/share/edk2/ovmf/OVMF_CODE.fd; do
    [[ -f "$f" ]] && { CODE="$f"; break; }
  done
  [[ -n "$CODE" ]] || { echo "✗ No UEFI firmware: sudo zypper install qemu-ovmf-x86_64 (or use --bios)" >&2; exit 1; }
  VARS="$(mktemp --suffix=.vars)"; trap 'rm -f "$VARS"' EXIT
  VARS_SRC="${CODE/code/vars}"; [[ -f "$VARS_SRC" && "$VARS_SRC" != "$CODE" ]] && cp "$VARS_SRC" "$VARS" || truncate -s 4M "$VARS"
  ARGS+=(-drive "if=pflash,format=raw,readonly=on,file=$CODE" -drive "if=pflash,format=raw,file=$VARS")
fi

echo "■ Booting $(basename "$ISO") ($FIRMWARE)"
qemu-system-x86_64 "${ARGS[@]}"
