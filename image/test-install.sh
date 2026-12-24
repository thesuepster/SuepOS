#!/usr/bin/env bash
# Install the newest ISO onto a virtual disk with the real installer, clicking
# through it like a person would. Then start the installed system twice, each time
# from a fresh copy: once to test the theme from boot to desktop, once to test
# snapshots and `spkg undo`, restarts included. Nothing is kept.
#
#     image/test-install.sh [path/to.iso]
#
# SUEPOS_SHOTS=dir keeps screenshots of the installer, the boot and the desktop.
# Needs QEMU with KVM, UEFI firmware (Debian/Ubuntu package: ovmf), and xorriso.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$REPO/image/vm-lib.sh"
ISO="${1:-$(newest_iso "$REPO")}"
[[ -f "$ISO" ]] || { echo "✗ No ISO found. Build one with image/build.sh" >&2; exit 1; }
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
SHOTS="${SUEPOS_SHOTS:-$TMP/shots}"; mkdir -p "$SHOTS"

CODE="" VARS=""
for d in /usr/share/OVMF:OVMF_CODE_4M.fd:OVMF_VARS_4M.fd /usr/share/qemu:ovmf-x86_64-4m-code.bin:ovmf-x86_64-4m-vars.bin; do
  IFS=: read -r dir c v <<< "$d"
  [[ -f "$dir/$c" ]] && { CODE="$dir/$c" VARS="$dir/$v"; break; }
done
[[ -n "$CODE" ]] || { echo "✗ No UEFI firmware found" >&2; exit 1; }
cp "$VARS" "$TMP/vars.fd"

mkdir "$TMP/cd"
cp "$REPO/spkg/test/undo.sh" "$REPO/spkg/test/fixture-repo.sh" "$REPO/theme/test/theme.sh" "$TMP/cd/"
cat > "$TMP/cd/install.sh" <<'EOF'
#!/bin/bash
# Runs as root in the live session.
LOG=/root/.cache/calamares/session.log
finish() { echo "INSTALL-EXIT=$1"; sync; sleep 1; systemctl poweroff --force; exit; }
trouble() { shot trouble; echo "✗ $1"; tail -60 "$LOG" 2>/dev/null; finish 1; }
nm-online -q -t 90 || { echo "✗ No network in the VM"; finish 1; }
apt-get update -qq >/dev/null 2>&1
apt-get install -y -qq --no-install-recommends xvfb xdotool openbox imagemagick x11-utils >/dev/null 2>&1 || { echo "✗ Can't get the tools for driving the installer"; finish 1; }
mkdir -p /run/shots; mount -t 9p -o trans=virtio,version=9p2000.L shots /run/shots
export DISPLAY=:99 QT_QPA_PLATFORM=xcb LC_ALL=en_US.UTF-8
LIVE="$(id -nu 1000)"
live_desktop() { # live_desktop <what it means when it's there> <when it isn't>
  for _ in $(seq 90); do pgrep -u "$LIVE" -x plasmashell >/dev/null && { echo "  · $1"; return; }; sleep 1; done
  echo "✗ $2"; WRONG=1; why
}
why() {
  cat /etc/sddm.conf /etc/sddm.conf.d/* 2>/dev/null; cat /proc/cmdline; loginctl list-sessions --no-pager
  journalctl -b --no-pager -o short-monotonic | grep -v -E 'kernel|audit' | grep -i -E 'sddm|plasma|kwin|session|pam|live' | tail -120
}
live_desktop "The live desktop is up" "The live session didn't log itself in"
Xvfb :99 -screen 0 1024x768x24 >/dev/null 2>&1 & sleep 2
openbox >/dev/null 2>&1 &
shot() { import -window root "/run/shots/$(date +%H%M%S)-$1.png" 2>/dev/null; echo "  · $1"; }
key() { xdotool key --clearmodifiers "$@"; sleep "${PAUSE:-2}"; }
type() { xdotool type --delay 60 "$1"; sleep 1; }

calamares -d >/run/calamares.out 2>&1 &
for _ in $(seq 60); do xdotool search --onlyvisible --class calamares >/dev/null 2>&1 && break; sleep 1; done
sleep 15 # it checks the disk, memory and network first
shot welcome;   key alt+n
[ "$(timedatectl show -p Timezone --value)" != UTC ] && echo "  · Time zone found: $(timedatectl show -p Timezone --value)" || { echo "✗ The live session is still on UTC"; journalctl -u suepos-live-clock --no-pager | tail; WRONG=1; }
[ "$(uname -n)" = suepos-live ] || { echo "✗ The live system is called $(uname -n)"; WRONG=1; }
sleep 3; shot location;  key alt+n
shot keyboard;  key alt+n
sleep 5; shot disk;      key alt+n
sleep 2; shot user-empty
type "Suep Tester"; key Tab     # name; the login name follows from it
key ctrl+a; type "tester"; key Tab
type "suepos-test"; key Tab     # must be empty, or the name comes out wrong
# "Require strong passwords" is ticked, so a weak one must not get past this page.
# If it does, it becomes the password, and nobody can log in later.
type "12345678"; key Tab; type "12345678"
sleep 2; shot user-weak; key alt+n
sleep 2; shot user-still
key ctrl+a; type "correct horse 42"; key shift+Tab; key ctrl+a; type "correct horse 42"
sleep 2; shot user;      key alt+n
sleep 2; shot summary;   key alt+i
shot confirm;   key alt+i
for i in $(seq 240); do
  sleep 5
  mount | grep -q ' /tmp/calamares-root' && SEEN=1
  [ -n "${SEEN:-}" ] && ! mount | grep -q ' /tmp/calamares-root' && break
  [ $((i % 12)) = 0 ] && shot "installing-$i"
  pgrep -x calamares >/dev/null || trouble "The installer quit"
  [ "$i" = 24 ] && [ -z "${SEEN:-}" ] && trouble "The installer didn't start installing"
  [ "$i" = 240 ] && trouble "The installer didn't finish in 20 minutes"
done
sleep 5; shot finished
grep -i -E 'ERROR|failed' "$LOG" | tail -20
DISK="$(lsblk -pnro NAME,FSTYPE | awk '$2=="btrfs"{print $1; exit}')"
mount "$DISK" -o subvol=@ /mnt || trouble "There is no installed system"
cat /mnt/etc/fstab; ls /mnt/boot
[ "$(cat /mnt/etc/hostname)" = suepos-test ] || { echo "✗ The computer is called '$(cat /mnt/etc/hostname)'"; WRONG=1; }
ls /mnt/usr/local/sbin/suepos-live-* /mnt/etc/systemd/system/suepos-live-* /mnt/home/live 2>/dev/null && { echo "✗ Parts of the live session were installed too"; WRONG=1; }
# The live desktop has to last through an install, and come back if it ever ends.
[ "$(journalctl -b -t sddm-helper | grep -c 'session opened for user live')" = 1 ] || { echo "✗ The live desktop didn't last"; WRONG=1; why; }
pkill -KILL -u "$LIVE"; sleep 5
live_desktop "The live desktop comes back by itself" "The live desktop doesn't come back after it ends"
finish "${WRONG:-0}"
EOF
cat > "$TMP/cd/installed.sh" <<'EOF'
#!/bin/bash
# Runs as root at every start of the installed system.
cat > /etc/polkit-1/rules.d/00-spkg-test.rules <<R
polkit.addRule(function(a, s) { if (a.id.indexOf("org.freedesktop.Flatpak.") == 0 && s.user == "$(id -nu 1000)") return "yes"; });
R
nm-online -q -t 60 && ONLINE=--online
export UNDO_TEST_PASSWORD="correct horse 42"
exec bash "$(dirname "$0")/undo.sh" ${ONLINE:-}
EOF
test_cd "$TMP/cd" "$TMP/test.iso"
live_kernel "$ISO" "$TMP"
DISK="$TMP/disk.raw"
truncate -s 40G "$DISK"

vm() { # vm <minutes> <log> <qemu options...>
  local minutes="$1" log="$2"; shift 2
  timeout "${minutes}m" qemu-system-x86_64 \
    -enable-kvm -cpu host -smp "$(nproc)" -m "${SUEPOS_TEST_RAM:-8G}" -machine q35 \
    -display none -vga virtio -monitor "unix:$TMP/monitor,server,nowait" -nic user,model=virtio-net-pci \
    -drive "if=pflash,format=raw,readonly=on,file=$CODE" -drive "if=pflash,format=raw,file=$TMP/vars.fd" \
    -drive "if=none,id=hd,format=${DISK##*.},file=$DISK,cache=unsafe,discard=unmap" -device virtio-blk-pci,drive=hd,bootindex=1 \
    -drive "file=$TMP/test.iso,media=cdrom,readonly=on" \
    "${UNIT_ARGS[@]}" "$@" -serial stdio < /dev/null | tee "$log" || echo "✗ The VM didn't finish"
}

screen() { "$REPO/image/vm-screen.py" "$TMP/monitor" "$@" || echo "✗ Can't reach the VM's screen"; }

echo "■ Installing $(basename "$ISO") on an empty disk"
test_unit install.sh
(sleep 100; screen shot "$SHOTS/live-desktop.png") &
vm 35 "$TMP/install.log" -no-reboot -drive "file=$ISO,media=cdrom,readonly=on" "${KERNEL_ARGS[@]}" \
  -virtfs "local,path=$SHOTS,mount_tag=shots,security_model=none"
grep -q 'INSTALL-EXIT=0' "$TMP/install.log" || { echo "✗ The installation failed"; exit 1; }

# Each test gets the disk and firmware settings as the installer left them.
cp "$TMP/vars.fd" "$TMP/installed-vars.fd"
fresh() { DISK="$TMP/$1.qcow2"; qemu-img create -q -f qcow2 -b "$TMP/disk.raw" -F raw "$DISK"; cp "$TMP/installed-vars.fd" "$TMP/vars.fd"; }

echo "■ Starting the installed system and testing the theme on it"
fresh theme; test_unit theme.sh
screen watch "$SHOTS" 60 &
vm 25 "$TMP/theme.log" | while IFS= read -r line; do
  printf '%s\n' "$line"
  case "$line" in
    THEME-SHOT=*) name="${line#THEME-SHOT=}"; screen shot "$SHOTS/theme-${name//[^a-z-]/}.png" ;;
    THEME-LOGIN*) screen type "correct horse 42" ;;
    THEME-REBOOT*) mkdir -p "$SHOTS/green"; screen watch "$SHOTS/green" 30 & ;;
  esac
done
grep -q 'THEME-TEST-EXIT=0' "$TMP/theme.log" && echo "■ The theme holds from boot to desktop" || { echo "✗ The theme tests failed"; FAILED=1; }

echo "■ Starting the installed system and testing snapshots on it"
fresh undo; test_unit installed.sh
vm 30 "$TMP/undo.log"
grep -q 'UNDO-TEST-EXIT=0' "$TMP/undo.log" && echo "■ spkg undo works on an installed SuepOS" || { echo "✗ The undo tests failed"; FAILED=1; }
exit "${FAILED:-0}"
