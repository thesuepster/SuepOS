# spkg

The SuepOS package manager: one command over APT and Flatpak. Both stay the
real engines. spkg coordinates them and never resolves dependencies itself.

```sh
spkg search vlc          # every source at once; ✓ installed, ↑ has an update
spkg info vlc
spkg install vlc         # shows what will happen, then asks
spkg remove vlc          # --purge deletes config files too
spkg update              # refresh the lists and update everything
spkg clean               # dependencies and runtimes nothing needs
spkg history             # what changed, and when, including outside spkg
spkg undo                # take back the last change (at the next restart)
spkg snap                # the snapshots: number, date, reason, size
spkg doctor --fix        # check everything, repair what can be repaired
```

`man spkg` has every option.

## How it behaves

- **You run it as yourself.** `sudo spkg` is refused. Only the APT step goes
  through `sudo` (or `pkexec` when a graphical app runs spkg). Flatpak asks
  through polkit and never runs as root.
- **Flatpaks are system-wide only**, so install, update and remove always mean
  the same app.
- **The native package wins** when a name exists in both. `flatpak:name` or
  `--flatpak` overrides that.
- **Removals are never silent.** Anything you didn't name gets its own red list
  and a question where Enter means no. `-y` doesn't agree to it either, unless
  you add `--allow-removals`.
- **Updates that need removals** are left out of `spkg update` and offered
  separately.
- **Results are checked.** After APT or Flatpak finishes, spkg looks at what is
  really installed. If anything failed, it says what, and the exit code isn't 0.

## For other programs

`--json` works with every command and puts only JSON on stdout. Changes also
need `--yes` or `--dry-run`. `schema` goes up if a field changes meaning.

## Snapshots

On an installed SuepOS, every change gets one btrfs snapshot first, named after
what it does ("Before: installing vlc"). [Stage 4](../docs/stage-4-snapshots.md)
explains the design.

`spkg` itself never needs root for this. A small helper,
`/usr/libexec/spkg/snapshot`, does the work:

| Who runs it | For |
|---|---|
| APT, through a `DPkg::Pre-Install-Pkgs` hook | The snapshot before a change, whoever starts it |
| spkg, through `sudo` without a password | Listing, comparing, and the snapshot before a Flatpak change |
| spkg, through `sudo` or `pkexec` | `undo`, `snap new`, `pin`, `unpin`, `delete` |
| systemd | The weekly snapshot, and tidying up after an undo |
| The installer | `setup`, which turns it all on |

Without the installer's btrfs layout the helper does nothing, so spkg still
works in the live session, in containers and on other systems.

## Working on it

```sh
go test ./...            # unit tests; no dependencies to download
./build.sh               # out/debs/spkg_<version>_amd64.deb, via the build box
test/e2e.sh              # against real APT; changes the system, so use a VM
../image/test-vm.sh      # the same tests inside a freshly built SuepOS ISO
../image/test-install.sh # installs that ISO, then test/undo.sh across restarts
```

| Package | What |
|---|---|
| `internal/pkg` | Shared types and the `Backend` interface |
| `internal/apt`, `internal/flatpak` | The two backends |
| `internal/cli` | Commands |
| `internal/snap` | Snapshots and rollback, used by the root helper (`cmd/snapshot`) |
| `internal/history` | Transaction log, merged with APT's own |
| `internal/run` | Running tools, with a fake for tests |
| `internal/ui` | Panels, tables, colors |

To release, add an entry to `debian/changelog` with a higher version, then run
`build.sh` and `apt/scripts/publish.sh`.
