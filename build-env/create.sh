#!/usr/bin/env bash
# Create the SuepOS Debian 13 build container on the Tachyon (openSUSE Tumbleweed).
#
# live-build needs real root (debootstrap, chroot, mounts), so this is a
# *rootful* distrobox: podman runs through sudo and the container is privileged.
# Your $HOME is shared with the container, so the repo checkout is visible inside.
set -euo pipefail

NAME="${SUEPOS_BUILD_BOX:-suepos-build}"
IMAGE="docker.io/library/debian:trixie"

PACKAGES=(
  # image building
  live-build debootstrap squashfs-tools xorriso mtools dosfstools
  grub-efi-amd64-bin grub-pc-bin isolinux syslinux-common
  # packaging and the APT repo
  dpkg-dev devscripts debhelper golang-go reprepro gnupg pinentry-curses rclone
  # general tools
  git curl ca-certificates python3 python3-tomli qemu-utils
)

if ! command -v distrobox >/dev/null || ! command -v podman >/dev/null; then
  echo "Installing distrobox and podman (Tumbleweed)…"
  sudo zypper --non-interactive install distrobox podman
fi

if distrobox list --root 2>/dev/null | grep -qw "$NAME"; then
  echo "Container '$NAME' already exists. Enter it with: distrobox enter --root $NAME"
  exit 0
fi

distrobox create --root \
  --name "$NAME" \
  --image "$IMAGE" \
  --additional-packages "${PACKAGES[*]}"

echo
echo "Done. Enter it with:   distrobox enter --root $NAME"
echo "Check it with:         distrobox enter --root $NAME -- bash $(dirname "$0")/check.sh"
