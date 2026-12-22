# Stage 3: spkg v3

**Done when:** all four spkg phases pass on a clean SuepOS VM.

spkg lives in [`spkg/`](../spkg/README.md). It was written fresh for APT and
Flatpak in Go, using only the standard library.

## What the image gets

| `suepos.toml` | Becomes |
|---|---|
| `[packages] own` | `spkg`, built from this repo by `image/build.sh` and installed from the local `.deb`, so an ISO never waits for a publish |
| `[desktop] packages` | `flatpak` |
| `[flatpak] remotes` | Flathub, set up system-wide |

The image also carries the `apt.suep.org` source and its public key, so an
installed SuepOS gets newer spkg versions through `spkg update`.

## Testing

`.github/workflows/spkg.yml` runs on every pull request that touches spkg or
the image:

1. **Debian 13**: unit tests, the `.deb`, lintian, and `spkg/test/e2e.sh`
   against real APT with a small repo of made-up packages.
2. **Clean SuepOS VM**: builds the ISO, boots it, and runs the same tests plus
   real installs from Debian and Flathub (`image/test-vm.sh`).

`image/test-vm.sh` also works on the Tachyon after `image/build.sh`.

## Publishing spkg

```sh
spkg/build.sh             # out/debs/spkg_<version>_amd64.deb
apt/scripts/publish.sh    # adds it to the repo, signs, uploads
```

## The v2 problems

| # | v2 | v3 |
|---|---|---|
| 1 | `info` blank for local packages | Installed packages are described by dpkg |
| 2 | Search hid the installed version | Shows `1.0 → 2.0` |
| 3 | ✓ meant "in any source" | Checked per source |
| 4 | Repeated results | One line per name and source |
| 5 | About 3 processes per result | One query per backend |
| 6 | Another app's Flatpak version | Version comes from the same row |
| 7 | `gtk+` broke search | Input is escaped, names are validated |
| 8 | Failures ignored, exit code 0 | Results checked against what's installed |
| 9 | Mixed root and user | Normal user; only the APT step is elevated |
| 10 | `curl \| sudo bash` | A `.deb` in the signed repo |
| 11 | `doctor` only looked for binaries | Real checks, with `--fix` |
| 12 | No log | `spkg history` |
