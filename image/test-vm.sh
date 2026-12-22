#!/usr/bin/env bash
# Boot the newest ISO in a VM without a window, run spkg's end-to-end tests
# inside it, and report. Nothing is kept; the ISO itself is not modified.
#
#     image/test-vm.sh [path/to.iso]
#
# The test files go in on a second CD. A systemd unit that runs them is handed
# to the VM as an SMBIOS credential (systemd 256+), so the system that boots is
# exactly what ships. The boot menu waits for a keypress, so QEMU starts the
# ISO's kernel directly, with the menu's own options plus a serial console.
# Needs QEMU with KVM, and xorriso.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ISO="${1:-$(ls -t "$REPO"/out/*.iso 2>/dev/null | head -n1 || true)}"
[[ -f "$ISO" ]] || { echo "✗ No ISO found. Build one with image/build.sh" >&2; exit 1; }
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

mkdir "$TMP/cd"
cp "$REPO/spkg/test/e2e.sh" "$REPO/spkg/test/fixture-repo.sh" "$TMP/cd/"
cat > "$TMP/cd/run.sh" <<'EOF'
#!/bin/bash
# Runs as root inside the VM.
finish() { echo "SPKG-TEST-EXIT=$1"; sync; sleep 1; systemctl poweroff --force; }
cp -r "$(dirname "$0")" /tmp/spkg-test; chmod -R a+rX /tmp/spkg-test; chmod +x /tmp/spkg-test/*.sh
nm-online -q -t 90 || { echo "✗ No network in the VM"; finish 1; exit; }
USERNAME="$(id -nu 1000)"
# Flatpak's polkit rules want a person at the screen. This service isn't one.
cat > /etc/polkit-1/rules.d/00-spkg-test.rules <<R
polkit.addRule(function(a, s) { if (a.id.indexOf("org.freedesktop.Flatpak.") == 0 && s.user == "$USERNAME") return "yes"; });
R
systemctl is-active -q sddm && echo "■ The desktop is up" || { echo "✗ The desktop didn't start"; finish 1; exit; }
runuser -l "$USERNAME" -s /bin/bash -c "/tmp/spkg-test/e2e.sh --online"
finish $?
EOF
xorriso -as mkisofs -quiet -V SPKGTEST -R -o "$TMP/test.iso" "$TMP/cd" 2>/dev/null

cred() { printf 'type=11,value=io.systemd.credential.binary:%s=%s' "$1" "$(base64 -w0)"; }
UNIT="$(cred systemd.extra-unit.spkg-test.service <<'EOF'
[Unit]
Description=spkg end-to-end tests
After=multi-user.target graphical.target NetworkManager.service
[Service]
Type=oneshot
TimeoutStartSec=infinity
StandardOutput=tty
StandardError=tty
TTYPath=/dev/ttyS0
ExecStart=/bin/bash -c 'mkdir -p /run/spkg-cd && mount -o ro /dev/disk/by-label/SPKGTEST /run/spkg-cd && exec bash /run/spkg-cd/run.sh'
EOF
)"
DROPIN="$(cred systemd.unit-dropin.graphical.target <<'EOF'
[Unit]
Wants=spkg-test.service
EOF
)"

from_iso() { xorriso -osirrox on -indev "$ISO" -extract "$1" "$2" >/dev/null 2>&1; }
from_iso /boot/grub/grub.cfg "$TMP/grub.cfg"
# "linux /live/vmlinuz-6.12 boot=live ..." and "initrd /live/initrd.img-6.12"
read -r _ KERNEL OPTIONS <<< "$(grep -m1 -E '^\s*linux\s+/live/' "$TMP/grub.cfg")"
read -r _ INITRD <<< "$(grep -m1 -E '^\s*initrd\s+/live/' "$TMP/grub.cfg")"
[[ -n "$KERNEL" && -n "$INITRD" ]] || { echo "✗ Can't find the kernel in the ISO's boot menu:" >&2; cat "$TMP/grub.cfg" >&2; exit 1; }
from_iso "$KERNEL" "$TMP/kernel"; from_iso "$INITRD" "$TMP/initrd"
OPTIONS="$(sed -E 's/\bfindiso=\S*//; s/\bsplash\b//' <<< "$OPTIONS") console=ttyS0 systemd.mask=serial-getty@ttyS0.service"
echo "■ Kernel options: $OPTIONS"

echo "■ Booting $(basename "$ISO") and testing spkg in it (about 5 minutes)"
timeout "${SUEPOS_TEST_TIMEOUT:-1500}" qemu-system-x86_64 \
  -enable-kvm -cpu host -smp "$(nproc)" -m "${SUEPOS_TEST_RAM:-10G}" -machine q35 \
  -display none -vga virtio -no-reboot -monitor none \
  -nic user,model=virtio-net-pci \
  -drive "file=$ISO,media=cdrom,readonly=on" -drive "file=$TMP/test.iso,media=cdrom,readonly=on" \
  -kernel "$TMP/kernel" -initrd "$TMP/initrd" -append "$OPTIONS" \
  -smbios "$UNIT" -smbios "$DROPIN" \
  -serial stdio < /dev/null | tee "$TMP/log" || echo "✗ The VM didn't finish"
grep -q 'SPKG-TEST-EXIT=0' "$TMP/log" && echo "■ spkg passes on a clean SuepOS" || { echo "✗ spkg tests failed on SuepOS"; exit 1; }
