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
. "$REPO/image/vm-lib.sh"
ISO="${1:-$(newest_iso "$REPO")}"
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
test_cd "$TMP/cd" "$TMP/test.iso"
test_unit run.sh
live_kernel "$ISO" "$TMP"

echo "■ Booting $(basename "$ISO") and testing spkg in it (about 5 minutes)"
timeout "${SUEPOS_TEST_TIMEOUT:-1500}" qemu-system-x86_64 \
  -enable-kvm -cpu host -smp "$(nproc)" -m "${SUEPOS_TEST_RAM:-10G}" -machine q35 \
  -display none -vga virtio -no-reboot -monitor none \
  -nic user,model=virtio-net-pci \
  -drive "file=$ISO,media=cdrom,readonly=on" -drive "file=$TMP/test.iso,media=cdrom,readonly=on" \
  "${KERNEL_ARGS[@]}" "${UNIT_ARGS[@]}" \
  -serial stdio < /dev/null | tee "$TMP/log" || echo "✗ The VM didn't finish"
grep -q 'SPKG-TEST-EXIT=0' "$TMP/log" && echo "■ spkg passes on a clean SuepOS" || { echo "✗ spkg tests failed on SuepOS"; exit 1; }
