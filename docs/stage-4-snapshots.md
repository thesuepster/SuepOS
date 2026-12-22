# Stage 4: snapshots and undo

**Done when:** `spkg undo` rolls back a bad install in the VM.

## Using it

```sh
spkg undo            # take back the last change, then restart
spkg snap            # number, date, reason, size
spkg undo 12         # go back to snapshot 12
spkg snap pin 12     # keep it for good
```

If SuepOS doesn't start anymore, pick **Snapshots** in the boot menu and choose
one. It runs as a trial. A window (or the login message) offers to keep it.

## The rules

- One snapshot before every change by spkg, plain `apt` or automatic updates.
  Never a before-and-after pair.
- The last 10 are kept, plus one weekly and any that are pinned.
- An undo takes effect at a restart. The replaced system becomes a snapshot, so
  an undo can be undone.
- Until that restart spkg refuses new changes, because they would be lost.

## Layout

The installer makes these btrfs subvolumes (`suepos.toml`, `[installer]`):

| Subvolume | Mounted on | In snapshots |
|---|---|---|
| `@` | `/` | yes |
| `@home` | `/home` | no |
| `@log` | `/var/log` | no |
| `@cache` | `/var/cache` | no |
| `@snapshots` | `/.snapshots` | holds them |

`@snapshots` is one more than the plan listed. Snapper would otherwise put the
snapshots inside `@`, the very thing an undo replaces.

Everything else is part of `@`, so an undo also takes back `/etc`, `/opt`,
`/root` and what services keep in `/var/lib`. Subvolumes inside `@`, such as
container storage, are moved along instead.

## How it works

- **Engine:** snapper makes, prunes and deletes the snapshots. Its timers,
  daemon and pair-making APT hook are off.
- **Undo:** the current system is saved as a snapshot, a writable copy of the
  chosen one is made, and the two names are exchanged in one step. `snapper
  rollback` isn't used, since it relies on a different layout.
- **Boot menu:** the plan named grub-btrfs, but Debian doesn't package it. spkg
  writes the list itself, to `/.snapshots/grub-snapshots.cfg`. `grub.cfg` only
  points there, so it stays right after an undo. Each entry starts the
  snapshot's own kernel.
- **Trial sessions:** snapshots are read-only. A small initramfs script puts a
  layer in memory on top.
- **Sizes** come from btrfs quotas, which the installer turns on.

## Testing

`image/test-install.sh` clicks through the real installer in a VM, then runs
`spkg/test/undo.sh` on the installed system over four restarts: a bad install
and its undo, undoing the undo, and a rescue from the boot menu. It runs on
every pull request that touches spkg or the image.

SuepOS installed before this stage has no `@snapshots`, so it needs a reinstall
to get snapshots.
