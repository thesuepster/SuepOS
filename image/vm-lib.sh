# Shared by test-vm.sh and test-install.sh: starts an ISO's kernel in QEMU and
# hands the VM a systemd unit to run, without modifying the ISO. Source it.

# cred <name>: the QEMU -smbios value that gives systemd (256+) a credential.
cred() { printf 'type=11,value=io.systemd.credential.binary:%s=%s' "$1" "$(base64 -w0)"; }

# test_unit <script>: sets UNIT_ARGS, which make the VM mount the CD labeled
# SPKGTEST and run a script from it once the desktop is up.
test_unit() {
  local unit dropin
  unit="$(cred systemd.extra-unit.spkg-test.service <<EOF
[Unit]
Description=spkg end-to-end tests
After=multi-user.target graphical.target NetworkManager.service
[Service]
Type=oneshot
TimeoutStartSec=infinity
StandardOutput=tty
StandardError=tty
TTYPath=/dev/ttyS0
ExecStart=/bin/bash -c 'mkdir -p /run/spkg-cd && mount -o ro /dev/disk/by-label/SPKGTEST /run/spkg-cd && exec bash /run/spkg-cd/$1'
EOF
)"
  dropin="$(cred systemd.unit-dropin.graphical.target <<'EOF'
[Unit]
Wants=spkg-test.service
EOF
)"
  UNIT_ARGS=(-smbios "$unit" -smbios "$dropin")
}

# test_cd <dir> <iso>
test_cd() { xorriso -as mkisofs -quiet -V SPKGTEST -R -o "$2" "$1" 2>/dev/null; }

# live_kernel <iso> <dir>: takes the kernel out of the ISO, since its boot menu
# waits for a key. Sets KERNEL_ARGS, with the menu's own options plus a serial
# console.
live_kernel() {
  local iso="$1" dir="$2" kernel options initrd
  from_iso() { xorriso -osirrox on -indev "$iso" -extract "$1" "$2" >/dev/null 2>&1; }
  from_iso /boot/grub/grub.cfg "$dir/grub.cfg"
  # "linux /live/vmlinuz-6.12 boot=live ..." and "initrd /live/initrd.img-6.12"
  read -r _ kernel options <<< "$(grep -m1 -E '^\s*linux\s+/live/' "$dir/grub.cfg")"
  read -r _ initrd <<< "$(grep -m1 -E '^\s*initrd\s+/live/' "$dir/grub.cfg")"
  [[ -n "$kernel" && -n "$initrd" ]] || { echo "✗ Can't find the kernel in the ISO's boot menu:" >&2; cat "$dir/grub.cfg" >&2; return 1; }
  from_iso "$kernel" "$dir/kernel"; from_iso "$initrd" "$dir/initrd"
  options="$(sed -E 's/\bfindiso=\S*//; s/\bsplash\b//' <<< "$options") console=ttyS0 systemd.mask=serial-getty@ttyS0.service"
  echo "■ Kernel options: $options"
  KERNEL_ARGS=(-kernel "$dir/kernel" -initrd "$dir/initrd" -append "$options")
}

newest_iso() { ls -t "$1"/out/*.iso 2>/dev/null | head -n1 || true; }
