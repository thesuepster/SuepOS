# SuepOS

*An operating system just for me.*

SuepOS is a personal Debian-based OS. Version numbers track Debian, and
codenames are space objects:

| SuepOS | Debian base | Codename |
|---|---|---|
| 13 | 13 "Trixie" | Andromeda |
| 14 | 14 "Forky" | Boötes Void |
| 15 | 15 "Duke" | Cygnus X-1 |

Editions: **Desktop** (KDE Plasma) → **Lite** (LXQt) → **Server** (headless).

## Layout

| Path | What |
|---|---|
| `suepos.toml` | The one file that describes SuepOS; the image is built from it |
| `image/` | Turns `suepos.toml` into a live ISO (`build.sh`) and boots or installs it in a VM (`run-vm.sh`) |
| `image/rootfs/` | Fixed files copied into the image as-is |
| `image/calamares/` | The installer's look (its config is generated) |
| `theme/` | Event Horizon, the look of SuepOS from boot menu to desktop, and `suep phosphor` |
| `spkg/` | The SuepOS package manager: one command over APT and Flatpak |
| `build-env/` | The Debian 13 build environment (distrobox/podman on the Tachyon) |
| `apt/` | The SuepOS APT repository at `https://apt.suep.org`: reprepro config, public key, publish scripts |
| `docs/` | Notes on how things are set up |

## The APT repo

```
# /etc/apt/sources.list.d/suepos.sources
Types: deb
URIs: https://apt.suep.org
Suites: andromeda
Components: main
Signed-By: /usr/share/keyrings/suepos-archive-keyring.gpg
```

The public key is at `apt/keys/suepos-archive-keyring.asc` and
`https://apt.suep.org/suepos-archive-keyring.gpg`. The private key is never
in this repository.
