#!/usr/bin/env bash
# Prove a clean Debian 13 can use apt.suep.org: fresh container, add the key
# and source, run apt update. Needs podman (works rootless).
set -euo pipefail
podman run --rm docker.io/library/debian:trixie bash -euc '
  apt-get update -qq && apt-get install -y -qq curl ca-certificates >/dev/null
  curl -fsSL https://apt.suep.org/suepos-archive-keyring.gpg -o /usr/share/keyrings/suepos-archive-keyring.gpg
  curl -fsSL https://apt.suep.org/suepos.sources -o /etc/apt/sources.list.d/suepos.sources
  apt-get update 2>&1 | grep -i suep
  apt-cache policy | grep -A1 apt.suep.org
  echo "■ apt.suep.org works"
'
