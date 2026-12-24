# Stage 1: suepos.toml → ISO

**Done when:** `suepos.toml` produces an ISO that boots in the QEMU/KVM VM.

## How it fits together

| File | What it does |
|---|---|
| `suepos.toml` | Describes the OS: name, version, Debian base, image format, live user, packages |
| `image/generate.py` | Reads `suepos.toml` and writes a live-build config (`auto/config`, package lists) |
| `image/build.sh` | Runs the generator and live-build inside the `suepos-build` box, copies the ISO to `out/` |
| `image/run-vm.sh` | Boots the newest ISO in `out/` in a throwaway QEMU/KVM VM (UEFI, or `--bios`) |

live-build's work tree and package cache are in `~/.cache/suepos/build`
(or `/var/tmp/suepos-build` inside the box if the shared home is mounted
`nodev`). Change `suepos.toml`, run `image/build.sh` again; never edit the
generated live-build files by hand.

## One-time fix: sudo inside the box

live-build needs root. If `sudo` inside `suepos-build` says "not in the
sudoers file", add a rule from the host (as root inside the box, so no sudo is
needed there):

```sh
sudo podman start suepos-build
sudo podman exec -u root suepos-build sh -c 'echo "suep ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/suepos-build && chmod 440 /etc/sudoers.d/suepos-build'
```

## Build and boot (on the Tachyon host)

```sh
image/build.sh                                   # ISO lands in out/
sudo zypper install qemu-x86 qemu-ovmf-x86_64    # one time
image/run-vm.sh                                  # UEFI; add --bios for legacy boot
```

The live session logs in automatically as `live` (password `live`, from live-config).
