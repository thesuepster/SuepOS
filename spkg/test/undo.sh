#!/usr/bin/env bash
# Tests snapshots and `spkg undo` on an installed SuepOS, across restarts.
# Changes and restarts the system it runs on, so use a throwaway VM.
#
#   test/undo.sh [--online]    # --online also installs a Flatpak from Flathub
#
# With UNDO_TEST_PASSWORD, the user's password, it also types that into sudo.
#
# Runs as root at every start (image/test-install.sh arranges that). Progress is
# kept in /home, which an undo leaves alone. Ends by powering off, after
# printing UNDO-TEST-EXIT=<0 or 1>.
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
STATE=/home/undo-test
REPO=/home/undo-test/repo
USERNAME="$(id -nu 1000)"
OUT="$(mktemp)"
mkdir -p "$STATE"
STAGE="$(cat "$STATE/stage" 2>/dev/null || echo 1)"

phase() { printf '\n■ %s\n' "$*"; }
ok()    { echo "  ✓ $1"; echo "ok $1" >> "$STATE/results"; }
bad()   { echo "  ✗ $1"; echo "BAD $1" >> "$STATE/results"; sed 's/^/      /' "$OUT" | tail -40; }
me()    { runuser -u "$USERNAME" -- env HOME="/home/$USERNAME" "$@"; }
t() { # t <name> <expected exit code> <command...>
  local name="$1" want="$2" got; shift 2
  "$@" > "$OUT" 2>&1 < /dev/null; got=$?
  if [[ "$got" == "$want" ]]; then ok "$name"; else bad "$name (exit $got, expected $want)"; fi
}
has()  { if grep -qF -- "$2" "$OUT"; then ok "$1"; else bad "$1 (no \"$2\" in the output)"; fi; }
is()   { if [[ "$2" == "$3" ]]; then ok "$1"; else echo "got '$2', expected '$3'" > "$OUT"; bad "$1"; fi; }
ver()  { dpkg-query -W -f='${db:Status-Abbrev}${Version}' "$1" 2>/dev/null | tr -d ' '; }
snaps() { me spkg snap --json 2>/dev/null | python3 -c "import json,sys; s=json.load(sys.stdin)['snapshots']; print($1)" 2>&1; }
top()  { mkdir -p /run/undo-top; mount -o subvolid=5 "$(findmnt -no SOURCE /.snapshots | sed 's/\[.*//')" /run/undo-top; "$@"; umount /run/undo-top; }
next() { echo "$1" > "$STATE/stage"; phase "Restarting"; sync; systemctl reboot; sleep 600; exit; }
finish() {
  echo; cp "$STATE/results" /dev/stdout | grep -c '^ok' | sed 's/$/ checks passed/'
  local code=0
  if grep '^BAD' "$STATE/results" || ! grep -q '^ok' "$STATE/results"; then code=1; fi
  echo "UNDO-TEST-EXIT=$code"; sync; sleep 1; systemctl poweroff --force; exit
}

echo; echo "■ Undo test, part $STAGE of 5, on $(. /etc/os-release; echo "$PRETTY_NAME")"
case "$STAGE" in
1)
  "$HERE/fixture-repo.sh" "$REPO" 1
  echo "deb [trusted=yes] file:$REPO ./" > /etc/apt/sources.list.d/undo-test.list
  apt-get update -q >/dev/null 2>&1
  # Passwords are typed in real life. Do that once; the rest goes without.
  if [[ -n "${UNDO_TEST_PASSWORD:-}" ]]; then
    phase "With a password"
    cat > "$STATE/type.py" <<'P'
import os, pty, sys, time
pid, tty = pty.fork()
if pid == 0:
    os.execvp(sys.argv[1], sys.argv[1:])
answers, seen, all_ = [(b"[Y/n]", b"y"), (b"assword", os.environ["UNDO_TEST_PASSWORD"].encode())], b"", b""
while True:
    try:
        data = os.read(tty, 4096)
    except OSError:
        break
    if not data:
        break
    seen += data; all_ += data
    if answers and answers[0][0] in seen:
        time.sleep(1); os.write(tty, answers.pop(0)[1] + b"\n"); seen = b""
print(all_.decode(errors="replace"))
sys.exit(1 if answers else os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
P
    t "install, answering its questions" 0 python3 "$STATE/type.py" runuser -u "$USERNAME" -- env HOME="/home/$USERNAME" spkg install st-lib
    is "it is installed" "$(ver st-lib)" "ii1.0"
  fi
  echo "$USERNAME ALL=(ALL:ALL) NOPASSWD: ALL" > /etc/sudoers.d/zz-undo-test
  echo "good settings" > /etc/undo-test.conf
  btrfs subvolume create /var/lib/undo-nested >/dev/null; echo kept > /var/lib/undo-nested/file

  phase "Layout"
  is "the system is in @" "$(findmnt -no FSROOT /)" "/@"
  is "snapshots are next to it" "$(findmnt -no FSROOT /.snapshots)" "/@snapshots"
  is "logs are kept apart" "$(findmnt -no FSROOT /var/log)" "/@log"
  is "nothing is snapshotted on a timer but the weekly one" \
    "$(systemctl list-unit-files 'snapper*.timer' 'spkg*.timer' --state=enabled --no-legend | awk '{print $1}')" "spkg-weekly-snapshot.timer"
  t "the boot menu has the snapshots" 0 grep -q spkg-snapshots /boot/grub/grub.cfg

  phase "One snapshot per change"
  START="$(snaps 'len(s)')"
  t "install with spkg" 0 me spkg install -y st-player
  has "mentions undo" "spkg undo"
  is "one snapshot" "$(snaps 'len(s)')" "$((START + 1))"
  is "with a readable name" "$(snaps 's[-1]["reason"]')" "Before: installing st-player"
  is "linked to the history" "$(snaps 's[-1]["id"]')" "$(me spkg history --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["history"][0]["id"])')"
  t "install with plain apt" 0 apt-get install -y st-c++
  is "one more" "$(snaps 'len(s)')" "$((START + 2))"
  is "named after what it does" "$(snaps 's[-1]["reason"]')" "Before: installing st-c++"
  is "snapper sees single snapshots only" "$(snapper --no-dbus --csvout list --columns type | sort -u | tr '\n' ' ')" "single type "
  t "looking needs no password" 0 me sudo -n -l /usr/libexec/spkg/snapshot list
  t "spkg snap" 0 me spkg snap
  cat "$OUT"
  is "sizes are known" "$(snaps 'all(x.get("size") is not None for x in s)')" "True"
  t "make one by hand" 0 me spkg snap new my own
  is "it is pinned" "$(snaps '(s[-1]["reason"], s[-1]["pinned"])')" "('my own', True)"
  PIN="$(snaps 's[-1]["number"]')"
  for i in 1 2 3 4 5 6; do apt-get purge -y st-c++ >/dev/null 2>&1; apt-get install -y st-c++ >/dev/null 2>&1; done
  is "the last 10 changes are kept" "$(snaps 'sum(x["kind"]=="change" for x in s)')" "10"
  is "and the pinned one" "$(snaps "[x['number'] for x in s if x['pinned']]")" "[$PIN]"
  t "weekly snapshot" 0 /usr/libexec/spkg/snapshot weekly
  t "and the next week's" 0 /usr/libexec/spkg/snapshot weekly
  is "only one is kept" "$(snaps 'sum(x["kind"]=="weekly" for x in s)')" "1"
  t "delete the pinned one" 0 me spkg snap delete -y "$PIN"
  is "it's gone" "$(snaps "$PIN in [x['number'] for x in s]")" "False"
  is "the boot menu lists what's there" "$(grep -c '^menuentry' /.snapshots/grub-snapshots.cfg)" "$(snaps 'len(s)')"
  t "doctor knows about snapshots" 0 bash -c "runuser -u $USERNAME -- spkg doctor | grep Snapshots | grep newest"
  cat > "$STATE/unattended-upgrade" <<'P'
import subprocess
for verb in ("purge", "install", "purge"):
    subprocess.run(["apt-get", verb, "-y", "st-c++"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
P
  LAST="$(snaps 's[-1]["number"]')"
  python3 "$STATE/unattended-upgrade"
  is "a program that calls dpkg many times gets one snapshot" \
    "$(snaps "[x['reason'] for x in s if x['number'] > $LAST]")" "['Before: automatic updates']"

  if [[ "${1:-}" == --online ]]; then
    phase "Flatpak"
    LAST="$(snaps 's[-1]["number"]')"
    t "install a Flatpak" 0 me spkg install -y flatpak:org.gnome.Mines
    is "gets one snapshot too" "$(snaps "[x['reason'] for x in s if x['number'] > $LAST]")" "['Before: installing Mines']"
    me spkg undo -n > "$OUT" 2>&1
    has "which undo would take back" "org.gnome.Mines"
  fi

  phase "A bad install"
  t "install it" 0 me spkg install -y st-suite
  echo "ruined" > /etc/undo-test.conf   # what a bad package might do
  rm -f /usr/bin/less
  echo "written after the change" > "$STATE/my-file"
  t "undo, just looking" 0 me spkg undo -n
  has "says what goes" "st-suite"
  t "undo" 0 me spkg undo -y
  cat "$OUT"
  if grep -q untidy "$OUT"; then bad "it left nothing untidy"; else ok "it left nothing untidy"; fi
  t "spkg snap still works" 0 me spkg snap
  has "and says what's coming" "at the next restart"
  t "nothing else can change until the restart" 1 me spkg install -y st-old
  has "and it says why" "waiting for a restart"
  is "the running system is untouched so far" "$(ver st-suite)" "ii1.0"
  next 2 ;;
2)
  phase "After the undo"
  is "the system starts from @" "$(findmnt -no FSROOT /)" "/@"
  is "the bad package is gone" "$(ver st-suite)" ""
  is "earlier installs are still there" "$(ver st-player)" "ii1.0"
  is "settings are back" "$(cat /etc/undo-test.conf)" "good settings"
  t "deleted system files are back" 0 test -x /usr/bin/less
  is "files in /home are untouched" "$(cat "$STATE/my-file")" "written after the change"
  is "subvolumes inside the system came along" "$(cat /var/lib/undo-nested/file 2>/dev/null)" "kept"
  top ls /run/undo-top > "$OUT"
  is "no leftovers on the disk" "$(grep -c -E '@undone|@new' "$OUT")" "0"
  is "startup went fine" "$(systemctl list-units --failed --no-legend --plain 'spkg*' 'systemd-remount*' '*.mount')" ""
  t "history" 0 me spkg history
  has "has the undo" "removing st-suite"
  is "what it was like before is a snapshot" "$(snaps 's[-1]["reason"]')" "Before: undoing installing st-suite"
  t "snapper reads that one too" 0 bash -c 'snapper --no-dbus list | grep -q "undoing installing st-suite"'
  me spkg undo -n > "$OUT" 2>&1
  BEFORE="$(snaps '[x["reason"] for x in s if x["kind"]=="change"][-2]')"   # -1 is the one just undone
  has "the next undo goes one further back" "$BEFORE"
  t "new changes still get snapshots" 0 me spkg install -y st-old
  is "with the next number" "$(snaps 's[-1]["reason"]')" "Before: installing st-old"
  SAVED="$(snaps '[x["number"] for x in s if x["kind"]=="undo"][-1]')"
  t "undo the undo" 0 me spkg undo -y "$SAVED"
  next 3 ;;
3)
  phase "After undoing the undo"
  is "the package is back" "$(ver st-suite)" "ii1.0"
  is "the later one isn't" "$(ver st-old)" ""
  is "so are the ruined settings" "$(cat /etc/undo-test.conf)" "ruined"
  phase "Boot rescue"
  t "install something" 0 me spkg install -y st-old
  N="$(snaps 's[-1]["number"]')"; echo "$N" > "$STATE/rescue"
  echo "terribly ruined" > /etc/undo-test.conf
  t "pick snapshot $N in the boot menu" 0 grub-reboot "spkg-snapshots>spkg-snapshot-$N"
  next 4 ;;
4)
  N="$(cat "$STATE/rescue")"
  phase "Running snapshot $N"
  t "the kernel was told" 0 grep -q "spkg.snapshot=$N" /proc/cmdline
  is "changes go to memory" "$(findmnt -no FSTYPE /)" "overlay"
  is "home is the real one" "$(findmnt -no FSROOT /home)" "/@home"
  is "the package isn't there" "$(ver st-old)" ""
  is "settings are from the snapshot" "$(cat /etc/undo-test.conf)" "ruined"
  t "the system is writable" 0 touch /etc/undo-test-touch
  is "startup went fine" "$(systemctl list-units --failed --no-legend --plain)" ""
  if systemctl cat sddm >/dev/null 2>&1; then t "the login screen is up" 0 systemctl is-active sddm; fi
  t "the login message explains" 0 grep -q "spkg undo" /etc/motd
  t "installing is refused" 1 me spkg install -y st-old
  has "with the way out" "spkg undo"
  t "spkg snap" 0 me spkg snap
  has "marks it" "running now"
  t "keep it" 0 me spkg undo -y
  cat "$OUT"
  # Only needed because this test chose the entry with grub-reboot: GRUB can't
  # clear that choice on btrfs by itself.
  top grub-editenv /run/undo-top/@/boot/grub/grubenv unset next_entry
  next 5 ;;
5)
  phase "After keeping the snapshot"
  is "it is the system now" "$(findmnt -no FSROOT /)" "/@"
  is "the package isn't there" "$(ver st-old)" ""
  is "settings are from the snapshot" "$(cat /etc/undo-test.conf)" "ruined"
  is "nothing from the trial session stayed" "$(ls /etc/undo-test-touch 2>/dev/null)" ""
  is "the replaced system is a snapshot" "$(snaps 's[-1]["kind"]')" "undo"
  is "with its settings" "$(cat "/.snapshots/$(snaps 's[-1]["number"]')/snapshot/etc/undo-test.conf")" "terribly ruined"
  is "subvolumes inside the system still came along" "$(cat /var/lib/undo-nested/file 2>/dev/null)" "kept"
  t "installing works again" 0 me spkg install -y st-old
  t "spkg snap" 0 me spkg snap
  cat "$OUT"
  is "the disk is healthy" "$(btrfs device stats / | awk '{s+=$2} END {print s}')" "0"
  finish ;;
esac
