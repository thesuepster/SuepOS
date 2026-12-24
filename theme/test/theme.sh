#!/bin/bash
# Checks the look of an installed SuepOS from boot to desktop, that `suep
# phosphor` changes all of it, and what it costs in memory and CPU.
# Changes and restarts the system it runs on, so use a throwaway VM.
#
# Runs as root at every start (image/test-install.sh arranges that). It can't
# log in or see the screen by itself, so it asks the outside for both, by
# printing THEME-LOGIN and THEME-SHOT=<name>. Ends by powering off, after
# printing THEME-TEST-EXIT=<0 or 1>.
set -uo pipefail
STATE=/var/lib/theme-test
USERNAME="$(id -nu 1000)"
OUT="$(mktemp)"
mkdir -p "$STATE"

# The budget. The VM has no graphics chip, so everything on screen costs CPU
# here that a real machine leaves to the GPU.
MAX_RAM_MB="${THEME_MAX_RAM_MB:-1600}"   # used at the desktop, nothing open
MAX_IDLE_CPU="${THEME_MAX_IDLE_CPU:-5}"  # percent of the whole machine

phase() { printf '\n■ %s\n' "$*"; }
ok()    { echo "  ✓ $1"; echo "ok $1" >> "$STATE/results"; }
bad()   { echo "  ✗ $1"; echo "BAD $1" >> "$STATE/results"; sed 's/^/      /' "$OUT" | tail -40; }
# t <name> <command...>: passes if the command does
t()     { local name="$1"; shift; if "$@" > "$OUT" 2>&1 < /dev/null; then ok "$name"; else bad "$name"; fi; }
is()    { if [[ "$2" == "$3" ]]; then ok "$1"; else echo "got '$2', expected '$3'" > "$OUT"; bad "$1"; fi; }
most()  { if awk "BEGIN {exit !($2 <= $3)}"; then ok "$1: $2 (at most $3)"; else : > "$OUT"; bad "$1: $2, over the budget of $3"; fi; }
empty() { if [[ -z "$2" ]]; then ok "$1"; else echo "$2" > "$OUT"; bad "$1"; fi; }
shot()  { echo "THEME-SHOT=$1"; sleep 3; }
wait_for() { local n="$1"; shift; for _ in $(seq "$n"); do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }

ticks() { awk '/^cpu / {print $2+$3+$4+$5+$6+$7+$8, $5+$6}' /proc/stat; }
cpu_percent() { # cpu_percent <seconds>: of the whole machine
  local a b c d; read -r a b <<< "$(ticks)"; sleep "$1"; read -r c d <<< "$(ticks)"
  awk "BEGIN {printf \"%.1f\", 100 * (1 - ($d - $b) / ($c - $a))}"
}
ram_mb() { awk '/^MemTotal/ {t=$2} /^MemAvailable/ {a=$2} END {printf "%d", (t-a)/1024}' /proc/meminfo; }

# As the user, inside their running desktop.
me() {
  local env=()
  while IFS= read -r -d '' v; do
    case "$v" in WAYLAND_DISPLAY=*|DISPLAY=*|DBUS_SESSION_BUS_ADDRESS=*|XDG_*|KDE_*|XAUTHORITY=*) env+=("$v") ;; esac
  done < "/proc/$(pgrep -u "$USERNAME" -x plasmashell | head -1)/environ"
  runuser -u "$USERNAME" -- env -C "/home/$USERNAME" HOME="/home/$USERNAME" SHELL=/usr/bin/fish "${env[@]}" "$@"
}
initrd_has() { lsinitramfs "/boot/initrd.img-$(uname -r)" | grep "$1" >/dev/null; }

boot_is() { # boot_is <mode>
  is "login screen is $1" "$(sed -n 's/^mode=//p' /etc/suepos/login.conf)" "$1"
  is "boot splash is $1" "$(plymouth-set-default-theme)" "suepos-$1"
  t  "and packed into the boot files" initrd_has "themes/suepos-$1/suepos.script"
  t  "boot menu is $1" grep -q "themes/suepos-$1/theme.txt" /boot/grub/grub.cfg
}
login_up() {
  t "the login screen is up" wait_for 60 pgrep -f sddm-greeter
  sleep 12
  empty "without an on-screen keyboard" "$(pgrep -f sddm-greeter | sed 's|.*|/proc/&/maps|' | xargs cat 2>/dev/null | grep -o 'platforminputcontexts/.*virtualkeyboard.*' | sort -u)"
  empty "without errors in its theme" "$(journalctl -b --no-pager -o cat | grep -E 'sddm-greeter.*(\.qml|Main|BlackHole).*(rror|not |ailed)|file:///usr/share/sddm/themes/suepos' | head)"
}
finish() {
  echo; grep -c '^ok' "$STATE/results" | sed 's/$/ checks passed/'
  local code=0
  if grep '^BAD' "$STATE/results" || ! grep -q '^ok' "$STATE/results"; then code=1; fi
  echo "THEME-TEST-EXIT=$code"; sync; sleep 1; systemctl poweroff --force; exit
}

case "$(cat "$STATE/stage" 2>/dev/null || echo 1)" in
1)
  phase "Boot and login"
  boot_is amber
  login_up
  shot login
  echo "  · CPU at the login screen: $(cpu_percent 8)% (the moving disk, drawn without a graphics chip)"
  echo "  · Boot: $(systemd-analyze 2>/dev/null | head -1)"

  phase "Traces of Debian's own look"
  empty "desktop-base is gone" "$(dpkg-query -W -f='${db:Status-Abbrev}' desktop-base 2>/dev/null | grep '^ii')"
  empty "none in the boot menu" "$(grep -v '^#' /boot/grub/grub.cfg | grep -i 'debian')"
  empty "none in the login messages" "$(grep -i 'debian' /etc/issue /etc/issue.net)"
  empty "none in the app menu" "$(grep -l -i -E '^(Name|Comment|Icon)=.*debian' /usr/share/applications/*.desktop /usr/share/wayland-sessions/*.desktop 2>/dev/null)"
  echo "  · Pictures that still say Debian (not shown anywhere by default):"
  find /usr/share/{icons,pixmaps,wallpapers,plymouth,images,sddm,plasma} -iname '*debian*' 2>/dev/null | head -20 | sed 's/^/      /'

  phase "Desktop"
  echo THEME-LOGIN
  t "the password typed into the login screen works" wait_for 120 pgrep -u "$USERNAME" -x plasmashell
  sleep 45
  shot desktop
  most "memory in use, MB" "$(ram_mb)" "$MAX_RAM_MB"
  most "CPU when idle, percent" "$(cpu_percent 20)" "$MAX_IDLE_CPU"
  ps -eo rss,comm --sort=-rss | head -9 | awk 'NR>1 {printf "      %4d MB  %s\n", $1/1024, $2}'
  empty "no errors from the theme's own files" "$(journalctl -b --no-pager -o cat | grep -E 'org\.suepos\.|eventhorizon' | grep -v -i 'binding loop' | grep -i -E 'error|cannot|failed' | head)"
  is "web links open in Firefox" "$(me xdg-mime query default x-scheme-handler/https)" "firefox-esr.desktop"
  grep -l 'x-scheme-handler/http' /usr/share/applications/*.desktop | sed 's|.*/|      also claims them: |'
  t "the terminal starts" me systemd-run --user --collect konsole --workdir "/home/$USERNAME"
  sleep 8; shot terminal
  me systemd-run --user --collect kinfocenter kcm_about-distro >/dev/null 2>&1; sleep 10; shot about
  pkill -x kinfocenter

  phase "suep phosphor"
  echo "$USERNAME ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/theme-test; chmod 440 /etc/sudoers.d/theme-test
  t "to green" me suep phosphor green
  sed 's/^/      /' "$OUT"
  sleep 6; shot desktop-green
  is "the desktop is green" "$(me kreadconfig6 --file kdeglobals --group General --key ColorScheme)" "EventHorizonGreen"
  boot_is green
  t "to blue, light, only the desktop" me suep phosphor blue --light --desktop-only
  sleep 6; shot desktop-blue-light
  is "login and boot stayed green" "$(sed -n 's/^mode=//p' /etc/suepos/palette)" "green"
  t "the icons are ours" test "$(me kreadconfig6 --file kdeglobals --group Icons --key Theme)" = event-horizon-light

  phase "The wallpaper sets the colors"
  rm -f /etc/sudoers.d/theme-test            # nothing here may need a password
  t "somebody is watching it" me systemctl --user is-active suepos-follow-wallpaper.path
  scheme_is() { [[ "$(me kreadconfig6 --file kdeglobals --group General --key ColorScheme)" == "$1" ]]; }
  system_is() { [[ "$(sed -n 's/^mode=//p' /etc/suepos/palette)" == "$1" ]] && ! pgrep -f phosphor-system; }
  t "picking the blue black hole" me plasma-apply-wallpaperimage /usr/share/wallpapers/BlackHole-Blue
  sleep 25                                   # already light blue, so nothing to change
  t "keeps the light blue desktop" scheme_is EventHorizonBlueLight
  t "picking the green Andromeda" me plasma-apply-wallpaperimage /usr/share/wallpapers/Andromeda-Green
  t "turns the desktop green and dark" wait_for 60 scheme_is EventHorizonGreen
  sleep 10; shot follow-green
  t "picking the blue one after it" me plasma-apply-wallpaperimage /usr/share/wallpapers/Andromeda-Blue
  t "turns the desktop blue" wait_for 60 scheme_is EventHorizonBlue
  t "and login and boot, without a password" wait_for 180 system_is blue
  sed 's/^/      /' "$OUT"
  me journalctl --user -u suepos-follow-wallpaper --no-pager -o cat 2>/dev/null | tail -12 | sed 's/^/      /'

  phase "A wallpaper of your own"
  t "picking one" me plasma-apply-wallpaperimage /usr/share/pixmaps/suepos.png
  t "brings the default theme" wait_for 60 scheme_is BreezeDark
  t "and offers to keep SuepOS's" wait_for 20 pgrep -u "$USERNAME" -x notify-send
  sleep 5; shot own-wallpaper
  t "going back to the green black hole" me plasma-apply-wallpaperimage /usr/share/wallpapers/BlackHole-Green
  t "brings the green theme back" wait_for 60 scheme_is EventHorizonGreen
  t "choosing to keep the theme" me suep phosphor --own-wallpaper keep
  t "and then a wallpaper of your own" me plasma-apply-wallpaperimage /usr/share/pixmaps/suepos.png
  sleep 25
  t "changes nothing" scheme_is EventHorizonGreen
  t "login and boot are done changing" wait_for 180 system_is green
  echo 2 > "$STATE/stage"; phase "Restarting"; sync; echo THEME-REBOOT; systemctl reboot; sleep 600 ;;
2)
  phase "After the restart"
  boot_is green
  login_up
  shot login-green
  finish ;;
esac
