#!/usr/bin/env bash
# End-to-end tests: the installed spkg against the real APT, dpkg and Flatpak.
# Changes the system it runs on, so use a container or VM.
#
#   test/e2e.sh            # as a normal user with passwordless sudo
#   test/e2e.sh --online   # also install and remove something from Debian and Flathub
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ONLINE="${1:-}"
REPO=/var/tmp/spkg-test-repo
SRC=/etc/apt/sources.list.d/spkg-test.list
PASS=0 FAILED=()
OUT="$(mktemp)"

phase() { printf '\n■ %s\n' "$*"; }
ok()    { PASS=$((PASS + 1)); echo "  ✓ $1"; }
bad()   { FAILED+=("$1"); echo "  ✗ $1"; sed 's/^/      /' "$OUT" | tail -40; }
# t <name> <expected exit code> <command...>: run it, keep its output in $OUT
t() {
  local name="$1" want="$2" got; shift 2
  "$@" > "$OUT" 2>&1 < /dev/null; got=$?
  if [[ "$got" == "$want" ]]; then ok "$name"; else bad "$name (exit $got, expected $want)"; fi
}
has()   { if grep -qF -- "$2" "$OUT"; then ok "$1"; else bad "$1 (no \"$2\" in the output)"; fi; }
hasnt() { if grep -qF -- "$2" "$OUT"; then bad "$1 (\"$2\" is in the output)"; else ok "$1"; fi; }
is()    { if [[ "$2" == "$3" ]]; then ok "$1"; else echo "got '$2', expected '$3'" > "$OUT"; bad "$1"; fi; }
ver()   { dpkg-query -W -f='${db:Status-Abbrev}${Version}' "$1" 2>/dev/null | tr -d ' '; }
json()  { python3 -c "import json,sys; d=json.load(open('$OUT')); print($1)" 2>&1; }

serve() { # serve <release>
  sudo rm -rf "$REPO"; sudo mkdir -p "$REPO"; sudo chown "$(id -u)" "$REPO"
  "$HERE/fixture-repo.sh" "$REPO" "$1"
}
cleanup() {
  sudo rm -f "$SRC" /tmp/st-fixed /tmp/st-slow-running /etc/apt/apt.conf.d/99spkg-test /tmp/spkg-hook.log
  sudo env DEBIAN_FRONTEND=noninteractive apt-get purge -y 'st-*' hello >/dev/null 2>&1
  sudo rm -rf "$REPO"
}
trap cleanup EXIT

[[ $EUID != 0 ]] || { echo "Run this as a normal user"; exit 2; }
sudo -n true || { echo "This needs passwordless sudo"; exit 2; }
serve 1
echo "deb [trusted=yes] file:$REPO ./" | sudo tee "$SRC" >/dev/null
sudo apt-get update -q >/dev/null 2>&1
echo "■ $(. /etc/os-release; echo "$PRETTY_NAME"), $(spkg --version), $(apt-get --version | head -1)"

phase "Phase 1: foundation"
t "refuses to run as root" 2 sudo spkg search st-player
has "and says what to do instead" "Run it without sudo"
t "unknown command" 2 spkg frobnicate
t "unknown option" 2 spkg search --purge st-player
t "--json refuses to guess an answer" 2 spkg install --json st-player
t "no answer means no" 3 spkg install st-player
is "and nothing was installed" "$(ver st-player)" ""
t "an unknown package fails" 1 spkg install -y st-nothing
has "with a reason" "not found"
t "names can't smuggle in options" 1 spkg install -y -- --allow-downgrades
t "names can't smuggle in removals" 1 spkg install -y st-player-

phase "Phase 2: core commands"
t "search" 0 spkg search st-player
has "finds the package" "st-player-plugins"
has "names the repo" "SuepTest"
t "search with regex characters" 0 spkg search st-c++
has "finds st-c++" "st-c++"
t "search --json" 0 spkg search --json --apt st-player
is "best match first" "$(json "d['packages'][0]['name']")" "st-player"
is "no duplicates" "$(json "len(d['packages'])==len({(p['name'],p['source']) for p in d['packages']})")" "True"
t "search with no results" 1 spkg search st-zzzz
t "info on an available package" 0 spkg info st-player
has "shows the version" "1.0"
has "shows the full description" "Second paragraph."
t "dry run" 0 spkg install -n st-player
has "lists the dependency" "st-lib"
is "and changes nothing" "$(ver st-player)" ""
t "install" 0 spkg install -y st-player
is "it is installed" "$(ver st-player)" "ii1.0"
is "so is its dependency" "$(ver st-lib)" "ii1.0"
t "install again" 0 spkg install -y st-player
has "says it's already there" "already installed"
t "one good and one bad name" 1 spkg install -y st-c++ st-nothing
is "the good one is installed" "$(ver st-c++)" "ii1.0"
t "a dependency installed by name" 0 spkg install -y st-lib
is "is no longer automatic" "$(apt-mark showauto st-lib)" ""
sudo apt-mark auto st-lib >/dev/null
t "a virtual package" 1 spkg install -y st-virtual
has "is explained" "other packages provide"
t "a package with missing dependencies" 1 spkg install -y st-unmet
has "says which" "st-missing"
spkg install -y st-player-plugins st-old st-suite >/dev/null 2>&1
t "-y won't remove what you didn't name" 1 spkg remove -y st-player
is "st-player is still there" "$(ver st-player)" "ii1.0"
t "--allow-removals does" 0 spkg remove -y --allow-removals st-player
is "st-player-plugins went with it" "$(ver st-player-plugins)" "rc1.0"
t "remove --purge clears config files afterwards" 0 spkg remove -y --purge st-player-plugins
is "nothing is left" "$(ver st-player-plugins)" ""
t "clean" 0 spkg clean -y --apt
is "the unused dependency is gone" "$(ver st-lib | cut -c1-2)" "rc"
t "essential packages are protected" 1 spkg remove -y --allow-removals dpkg
is "dpkg is still there" "$(ver dpkg | cut -c1-2)" "ii"

spkg install -y st-player >/dev/null 2>&1
serve 2
t "update dry run" 0 spkg update -n --apt
t "update one package" 0 spkg update -y st-player
is "it is updated" "$(ver st-player)" "ii2.0"
is "the others aren't" "$(ver st-suite)" "ii1.0"
t "search shows installed and new version" 0 spkg search st-suite
has "side by side" "1.0 → 2.0"
t "a safe update" 0 spkg update -y --apt
is "leaves out what needs a removal" "$(ver st-suite)$(ver st-old)" "ii1.0ii1.0"
t "update --full -y still protects packages" 1 spkg update -y --full --apt
is "nothing was removed" "$(ver st-old)" "ii1.0"
t "update --full with --allow-removals" 0 spkg update -y --full --allow-removals --apt
is "did the update" "$(ver st-suite)" "ii2.0"
is "and the removal" "$(ver st-old | cut -c1-2)" "rc"

phase "Phase 3: reliability"
t "history" 0 spkg history
has "lists the install" "installing st-player"
t "history --json" 0 spkg history --all --json
is "holds the last transaction" "$(json "d['history'][0]['status']")" "ok"
ID="$(json "d['history'][0]['id']")"
t "history detail" 0 spkg history "$ID"
has "has the versions" "1.0 → 2.0"
is "and matches APT's own log" "$(sudo grep -c "Spkg::Id=$ID" /var/log/apt/history.log)" "1"
sudo apt-get install -y st-provider >/dev/null 2>&1
t "history sees changes from plain apt" 0 spkg history
has "and labels them" "by apt"
t "a failing package fails" 1 spkg install -y st-broken
has "and is reported" "st-broken"
spkg history --json > "$OUT" 2>&1
is "the history says so" "$(json "d['history'][0]['status']")" "failed"
t "doctor notices the damage" 1 spkg doctor
has "and names the package" "st-broken"
touch /tmp/st-fixed
t "the next command repairs it first" 0 spkg install -y st-c++
is "st-broken is set up" "$(ver st-broken)" "ii1.0"
sudo rm -f /tmp/st-fixed
spkg install -y st-slow > "$OUT" 2>&1 < /dev/null &
SLOW=$!
for _ in $(seq 100); do [[ -e /tmp/st-slow-running ]] && break; sleep 0.1; done
sudo pkill -KILL -x 'apt-get|dpkg|st-slow.postins' # like a crash in the middle
wait "$SLOW"; is "a crash in the middle counts as interrupted" "$?" "130"
is "and leaves a half-installed package" "$(ver st-slow | cut -c1-2)" "iF"
touch /tmp/st-fixed
t "the next command finishes the job" 0 spkg remove -y st-player
is "st-slow is set up" "$(ver st-slow)" "ii1.0"
sudo python3 -c "
import fcntl, time
f = open('/var/lib/dpkg/lock-frontend', 'w'); fcntl.lockf(f, fcntl.LOCK_EX); open('/tmp/spkg-locked','w'); time.sleep(4)" &
while [[ ! -e /tmp/spkg-locked ]]; do sleep 0.1; done
t "waits while something else has the lock" 0 spkg remove -y st-broken
has "and says who" "is using APT right now"
sudo rm -f /tmp/spkg-locked
sudo apt-mark hold st-c++ >/dev/null
spkg doctor --json > "$OUT" 2>/dev/null
is "doctor reports held packages" "$(json "[c['detail'] for c in d['checks'] if c['name']=='Held back'][0]")" "st-c++"
sudo apt-mark unhold st-c++ >/dev/null

phase "Phase 4: SuepOS integration"
t "installed from a package" 0 dpkg -S "$(command -v spkg)"
t "man page" 0 test -e /usr/share/man/man1/spkg.1.gz
t "fish completion" 0 test -e /usr/share/fish/vendor_completions.d/spkg.fish
cat > /tmp/spkg-hook <<'H'
#!/bin/sh
grep '^Spkg::Reason' > /tmp/spkg-hook.log
H
sudo install -m 755 /tmp/spkg-hook /usr/local/bin/spkg-test-hook
printf '%s\n' 'DPkg::Pre-Install-Pkgs:: "/usr/local/bin/spkg-test-hook";' \
  'DPkg::Tools::Options::/usr/local/bin/spkg-test-hook::Version "2";' | sudo tee /etc/apt/apt.conf.d/99spkg-test >/dev/null
t "an install with an APT hook (what snapshots will use)" 0 spkg install -y st-broken
sudo cat /tmp/spkg-hook.log > "$OUT" 2>&1
has "the hook gets a readable reason (APT percent-encodes it)" "Before:%20installing%20st-broken"
sudo rm -f /etc/apt/apt.conf.d/99spkg-test /usr/local/bin/spkg-test-hook

if [[ "$ONLINE" == --online ]]; then
  phase "Online: Debian and Flathub"
  t "update everything" 0 spkg update -y
  t "install hello from Debian" 0 spkg install -y hello
  t "info names Debian as the source" 0 spkg info hello
  has "From Debian" "Debian"
  APP=org.gnome.Mines
  t "Flathub is set up" 0 bash -c 'flatpak remotes --system --columns=name | grep -qx flathub'
  t "search finds Flatpaks" 0 spkg search --flatpak "$APP"
  has "labeled Flathub" "Flathub"
  t "install a Flatpak" 0 spkg install -y "flatpak:$APP"
  t "it is system-wide" 0 bash -c "flatpak list --system --app --columns=application | grep -qx $APP"
  t "info on the Flatpak" 0 spkg info "$APP"
  has "says installed" "yes"
  t "Flatpak update" 0 spkg update -y --flatpak
  t "remove the Flatpak" 0 spkg remove -y "$APP"
  t "clean its runtimes" 0 spkg clean -y
  t "history has the Flatpak" 0 spkg history
  has "by name" "Mines"
  t "doctor is happy" 0 spkg doctor
  cat "$OUT"
fi

echo
if [[ ${#FAILED[@]} == 0 ]]; then
  echo "■ All $PASS checks passed"
else
  echo "■ $PASS passed, ${#FAILED[@]} FAILED:"; printf '  ✗ %s\n' "${FAILED[@]}"; exit 1
fi
