#!/usr/bin/env bash
# Prove a clean Debian 13 can use apt.suep.org: fresh container, add the key
# and source, run apt update, and fail on any warning about the SuepOS repo.
# Needs podman (works rootless).
set -euo pipefail
podman run --rm -e DEBIAN_FRONTEND=noninteractive docker.io/library/debian:trixie bash -euc '
  apt-get update -qq && apt-get install -y -qq curl ca-certificates >/dev/null
  curl -fsSL https://apt.suep.org/suepos-archive-keyring.gpg -o /usr/share/keyrings/suepos-archive-keyring.gpg
  curl -fsSL https://apt.suep.org/suepos.sources -o /etc/apt/sources.list.d/suepos.sources
  out=$(apt-get update 2>&1) || { echo "$out"; echo "✗ apt update failed"; exit 1; }
  echo "$out" | grep -i suep
  if echo "$out" | grep -E "^(W|E|Err):" | grep -qi suep; then echo "✗ apt complained about apt.suep.org"; exit 1; fi
  echo "■ apt.suep.org works: signed, trusted and readable by Debian 13"
'
