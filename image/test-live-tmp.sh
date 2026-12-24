#!/usr/bin/env bash
# TEMPORARY: starts the live system many times and says why it stops at the login screen.
set -euo pipefail
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"; . "$REPO/image/vm-lib.sh"
ISO="$(newest_iso "$REPO")"; TMP="$(mktemp -d)"; mkdir "$TMP/cd"
cp /usr/share/OVMF/OVMF_VARS_4M.fd "$TMP/vars.fd"
cat > "$TMP/cd/live.sh" <<'EOF'
#!/bin/bash
if grep -q withapt /proc/cmdline; then
  nm-online -q -t 60; apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends xvfb xdotool openbox imagemagick x11-utils >/dev/null 2>&1
fi
for _ in $(seq 45); do pgrep -u 1000 -x plasmashell >/dev/null && break; sleep 1; done
sleep 8
if pgrep -u 1000 -x plasmashell >/dev/null; then echo "LIVE-OK $(cut -d' ' -f1 /proc/uptime)"; journalctl -b --no-pager -o short-monotonic _COMM=sddm + _COMM=sddm-helper | tail -25; else
  echo "LIVE-BAD"; loginctl list-sessions --no-pager; coredumpctl --no-pager 2>/dev/null; cat /etc/sddm.conf.d/*
  journalctl -b --no-pager -o short-monotonic | grep -v ' audit' | awk '/suepos-live-session|sddm/{on=1} on' | cut -c1-260 | head -900
  tail -60 /home/live/.local/share/sddm/*.log
fi
sync; systemctl poweroff --force
EOF
test_cd "$TMP/cd" "$TMP/test.iso"; live_kernel "$ISO" "$TMP"; test_unit live.sh
for i in $(seq 14); do
  extra=""; [ $((i % 2)) = 0 ] && extra=" withapt"
  args=("${KERNEL_ARGS[@]}"); args[5]+="$extra"
  echo "■ Live start $i$extra"
  timeout 4m qemu-system-x86_64 -enable-kvm -cpu host -smp "$(nproc)" -m 8G -machine q35 -display none -vga virtio -nic user,model=virtio-net-pci \
    -drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd -drive "if=pflash,format=raw,file=$TMP/vars.fd" \
    -drive "file=$TMP/test.iso,media=cdrom,readonly=on" -drive "file=$ISO,media=cdrom,readonly=on" -no-reboot \
    "${UNIT_ARGS[@]}" "${args[@]}" -serial stdio </dev/null | sed -n '/LIVE-/,$p' || echo "✗ VM"
done
