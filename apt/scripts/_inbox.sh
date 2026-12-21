# Sourced by the apt scripts: if a needed tool is missing on the host,
# re-run the calling script inside the suepos-build container instead.
suepos_inbox() {
  local missing=0 t
  for t in "$@"; do command -v "$t" >/dev/null || missing=1; done
  (( missing == 0 )) && return 0
  if [[ -n "${CONTAINER_ID:-}" || -f /run/.containerenv ]]; then
    echo "Missing tools inside the container ($*). Re-run build-env/create.sh or: sudo apt install $*"; exit 1
  fi
  echo "■ Running inside the suepos-build container…"
  exec distrobox enter --root "${SUEPOS_BUILD_BOX:-suepos-build}" -- bash "$(realpath "$0")" "${ARGS[@]}"
}
