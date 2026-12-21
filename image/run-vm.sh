#!/usr/bin/env bash
# Boot SuepOS in a QEMU/KVM VM on the Tachyon host.
#
#     image/run-vm.sh               # live ISO only, nothing kept (newest ISO in out/)
#     image/run-vm.sh --install     # live ISO + a virtual disk to install onto
#     image/run-vm.sh --disk        # boot the installed virtual disk, no ISO
#     image/run-vm.sh --wipe        # delete the virtual disk and start fresh
#     image/run-vm.sh --bios ...    # legacy BIOS instead of UEFI
#     image/run-vm.sh path/to.iso
#
# The virtual disk and its UEFI settings live in out/vm/ (gitignored).
# Needs: sudo zypper install qemu-x86 qemu-tools qemu-ovmf-x86_64
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VMDIR="$REPO/out/vm"
DISK="$VMDIR/disk.qcow2" DISK_SIZE="${SUEPOS_DISK_SIZE:-40G}"
FIRMWARE=uefi MODE=live ISO="" CODE=""
for a in "$@"; do
  case "$a" in
    --bios) FIRMWARE=bios ;;
    --uefi) FIRMWARE=uefi ;;
    --install) MODE=install ;;
    --disk) MODE=disk ;;
    --wipe) rm -rf "$VMDIR"; echo "■ Deleted the virtual disk ($VMDIR)"; exit 0 ;;
    -*) echo "✗ Unknown option $a (see the top of $0)" >&2; exit 1 ;;
    *) ISO="$a" ;;
  esac
done

command -v qemu-system-x86_64 >/dev/null || { echo "✗ QEMU missing: sudo zypper install qemu-x86 qemu-tools qemu-ovmf-x86_64" >&2; exit 1; }
[[ -w /dev/kvm ]] || echo "! /dev/kvm isn't writable for you; the VM will be very slow (add yourself to the kvm group)"

if [[ $MODE != disk ]]; then
  [[ -n "$ISO" ]] || ISO="$(ls -t "$REPO"/out/*.iso 2>/dev/null | head -n1 || true)"
  [[ -f "$ISO" ]] || { echo "✗ No ISO found. Build one with image/build.sh" >&2; exit 1; }
fi
if [[ $MODE == disk && ! -f "$DISK" ]]; then
  echo "✗ No installed disk yet. Install first with: image/run-vm.sh --install" >&2; exit 1
fi

ARGS=(-enable-kvm -cpu host -smp 4 -m 4G
      -machine q35 -device virtio-vga -display gtk
      -nic user,model=virtio-net-pci)

if [[ $MODE == live ]]; then
  ARGS+=(-drive "file=$ISO,media=cdrom,readonly=on" -boot d)
else
  if [[ ! -f "$DISK" ]]; then
    command -v qemu-img >/dev/null || { echo "✗ qemu-img missing: sudo zypper install qemu-tools" >&2; exit 1; }
    mkdir -p "$VMDIR"
    qemu-img create -q -f qcow2 "$DISK" "$DISK_SIZE"
    echo "■ Created an empty $DISK_SIZE virtual disk: $DISK"
  fi
  # The disk is tried first; while it's empty the firmware falls through to the ISO.
  ARGS+=(-drive "if=none,id=hd,format=qcow2,file=$DISK" -device "virtio-blk-pci,drive=hd,bootindex=1")
  [[ $MODE == install ]] && ARGS+=(-drive "if=none,id=cd,media=cdrom,readonly=on,file=$ISO" -device "ide-cd,drive=cd,bootindex=2")
fi

if [[ $FIRMWARE == uefi ]]; then
  # Plain (no Secure Boot, no SMM) firmware. Tumbleweed names it
  # ovmf-x86_64-4m-code.bin these days; older names and other distros follow.
  shopt -s nullglob
  for f in /usr/share/qemu/ovmf-x86_64-4m-code.bin /usr/share/qemu/ovmf-x86_64-code.bin \
           /usr/share/qemu/ovmf-x86_64-4m.bin /usr/share/qemu/ovmf-x86_64.bin \
           /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd \
           /usr/share/edk2/ovmf/OVMF_CODE.fd /usr/share/qemu/ovmf-x86_64*code*.bin; do
    [[ -f "$f" && "$f" != *-ms-* && "$f" != *smm* && "$f" != *sev* && "$f" != *tdx* ]] && { CODE="$f"; break; }
  done
  if [[ -z "$CODE" ]]; then
    echo "✗ No usable UEFI firmware found. These are installed:" >&2
    ls /usr/share/qemu/ | grep -i ovmf >&2 || echo "  (none)" >&2
    echo "  Try again with: image/run-vm.sh --bios" >&2
    exit 1
  fi
  if [[ $MODE == live ]]; then
    VARS="$(mktemp --suffix=.vars)"; trap 'rm -f "$VARS"' EXIT
  else
    VARS="$VMDIR/uefi-vars.bin"   # kept, so the installed boot entry survives
  fi
  if [[ ! -s "$VARS" ]]; then
    VARS_SRC="${CODE/code/vars}"
    if [[ -f "$VARS_SRC" && "$VARS_SRC" != "$CODE" ]]; then cp "$VARS_SRC" "$VARS"; else truncate -s 4M "$VARS"; fi
  fi
  ARGS+=(-drive "if=pflash,format=raw,readonly=on,file=$CODE" -drive "if=pflash,format=raw,file=$VARS")
fi

case $MODE in
  live)    echo "■ Booting $(basename "$ISO") live ($FIRMWARE${CODE:+, $(basename "$CODE")})" ;;
  install) echo "■ Booting $(basename "$ISO") with the virtual disk attached ($FIRMWARE). Install from the desktop icon." ;;
  disk)    echo "■ Booting the installed SuepOS disk ($FIRMWARE)" ;;
esac
qemu-system-x86_64 "${ARGS[@]}"
