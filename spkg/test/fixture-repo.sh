#!/usr/bin/env bash
# Build a small APT repo of made-up packages, so the tests control every
# version and dependency. Usage: fixture-repo.sh <dir> <1|2>
# Release 1 is the starting point. Release 2 adds updates, one of which needs
# a package removed.
set -euo pipefail
DIR="$1" REL="$2"
POOL="$DIR/pool"
rm -rf "$DIR"; mkdir -p "$POOL"

# deb <name> <version> <summary> [extra control lines...]
deb() {
  local name="$1" ver="$2" sum="$3"; shift 3
  local t; t="$(mktemp -d)"
  mkdir -p "$t/DEBIAN" "$t/usr/share/$name" "$t/etc"
  echo "$ver" > "$t/usr/share/$name/version"
  echo "setting=1" > "$t/etc/$name.conf"
  echo "/etc/$name.conf" > "$t/DEBIAN/conffiles"
  {
    printf 'Package: %s\nVersion: %s\nArchitecture: all\nMaintainer: SuepOS tests <test@example.invalid>\n' "$name" "$ver"
    printf 'Section: misc\nPriority: optional\nInstalled-Size: 1234\nHomepage: https://example.invalid/%s\n' "$name"
    for l in "$@"; do echo "$l"; done
    printf 'Description: %s\n Longer text about %s.\n .\n Second paragraph.\n' "$sum" "$name"
  } > "$t/DEBIAN/control"
  if [[ "$name" == st-broken ]]; then
    # Fails until /tmp/st-fixed exists, like a bad maintainer script.
    printf '#!/bin/sh\n[ -e /tmp/st-fixed ] || { echo "st-broken: setup failed" >&2; exit 1; }\n' > "$t/DEBIAN/postinst"
    chmod 755 "$t/DEBIAN/postinst"
  fi
  if [[ "$name" == st-slow ]]; then
    printf '#!/bin/sh\n[ -e /tmp/st-fixed ] || { touch /tmp/st-slow-running; sleep 60; }\n' > "$t/DEBIAN/postinst"
    chmod 755 "$t/DEBIAN/postinst"
  fi
  dpkg-deb --root-owner-group -Zgzip -b "$t" "$POOL/${name}_${ver}_all.deb" >/dev/null
  rm -rf "$t"
}

v=1.0; [[ "$REL" == 2 ]] && v=2.0
deb st-player "$v" "Plays test media" "Depends: st-lib"
deb st-player-plugins 1.0 "Plugins for st-player" "Depends: st-player"
deb st-lib 1.0 "Shared library for the tests"
deb st-c++ 1.0 "Name full of regex characters"
deb st-broken 1.0 "Its setup script fails"
deb st-slow 1.0 "Its setup script takes a minute"
deb st-provider 1.0 "Provides a virtual package" "Provides: st-virtual"
deb st-unmet 1.0 "Depends on something that isn't there" "Depends: st-missing"
deb st-old 1.0 "Gets in the way of st-suite 2.0"
if [[ "$REL" == 2 ]]; then
  deb st-suite 2.0 "Conflicts with st-old from 2.0 on" "Conflicts: st-old"
else
  deb st-suite 1.0 "Conflicts with st-old from 2.0 on"
fi

cd "$DIR"
for f in pool/*.deb; do
  dpkg-deb -f "$f" | sed '/^Description:/,$d'
  printf 'Filename: %s\nSize: %s\nSHA256: %s\n' "$f" "$(stat -c %s "$f")" "$(sha256sum "$f" | cut -d' ' -f1)"
  dpkg-deb -f "$f" | sed -n '/^Description:/,$p'
  echo
done > Packages
{
  echo "Origin: SuepTest"; echo "Label: SuepTest"; echo "Suite: ./"; echo "Codename: test"
  echo "Date: $(LC_ALL=C date -Ru)"; echo "SHA256:"
  echo " $(sha256sum Packages | cut -d' ' -f1) $(stat -c %s Packages) Packages"
} > Release
