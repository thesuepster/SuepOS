# Stage 2: SuepOS identity + Desktop base

**Done when:** SuepOS installs and boots in the VM.

## What `suepos.toml` now drives

| Section | Becomes |
|---|---|
| `[os]`, `[branding]` | `/etc/os-release` (`ID=suepos`, `ID_LIKE=debian`), `/etc/issue`, the GRUB menu name, the installer's branding |
| `[desktop]` | KDE Plasma (`kde-plasma-desktop`, lighter than `kde-standard`), SDDM, Konsole as the default terminal |
| `[shell]` | fish as the login shell for every new user (root keeps bash) |
| `[trim]` | Baloo off, Akonadi purged, Discover's update notifier off |
| `[branding]` look | Breeze Dark by default, SuepOS wallpaper, login and lock screen, GRUB background, `bgrt` boot splash, the live ISO's boot menu splash; Debian's `desktop-base` theme is purged |
| `[installer]` | Calamares: erase-disk install on btrfs with `@`, `@home`, `@log`, `@cache` |

Debian's own files are diverted (`dpkg-divert`), so a `base-files` update
can't bring back "Debian GNU/Linux". `VERSION_CODENAME` stays `trixie` on
purpose: third-party repo setup scripts read it to pick their Debian suite.
The SuepOS codename is in `SUEPOS_CODENAME`.

The artwork in `image/art/` is a placeholder until the Event Horizon theme
(Stage 5). Following the plan, the black hole only appears at the bookends
(login and lock screen); the desktop wallpaper is the dark phosphor look,
with "Powered by Debian" in the corner.

## How it is built

`image/generate.py` writes three kinds of things into live-build's config:

- **Package lists**, one per section.
- **Files**: `image/rootfs/` copied as-is, plus generated ones. The
  Calamares config comes from `image/calamares.py`.
- **Hooks** that run inside the image after packages are installed, in this
  order: trim (purge `[trim].remove`, skipping any that would take a
  package the toml asked for with it), identity + shell + boot splash,
  installer.
- **Boot menu**: live-build's own templates, copied with the SuepOS splash.

## The installer

The live session logs straight into Plasma with an **Install SuepOS** icon
on the desktop. Calamares copies the live system to the disk, then removes
itself and the live-boot packages from the installed system.

- UEFI installs work offline (`grub-efi-amd64` is in the image).
- BIOS installs download `grub-pc` during the install, so they need internet.
- The installed user gets fish, `sudo`, and no root password.

## Trying it in the VM

```sh
image/build.sh                 # builds out/suepos-13-andromeda-desktop-amd64.iso
image/run-vm.sh                # live session only, nothing kept
image/run-vm.sh --install      # live ISO + a 40 GB virtual disk (out/vm/)
image/run-vm.sh --disk         # boot what you installed
image/run-vm.sh --wipe         # throw the virtual disk away
```

`out/*.packages` lists every package in the image, for deciding what else to trim.
