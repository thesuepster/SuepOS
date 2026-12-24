# Stage 5: the Event Horizon theme

**Done when:** boot, login and desktop are all themed, inside the performance budget.

## Using it

```sh
suep phosphor                   # which mode is in use
suep phosphor green             # amber, green or blue, everywhere at once
suep phosphor --light           # light desktop; --dark goes back
suep phosphor blue --desktop-only
```

Picking a SuepOS wallpaper does the same: choose "Andromeda Green" or "Black Hole
Blue" and everything else turns green or blue with it. The light Andromeda
wallpapers bring the light desktop; the black holes go with either.

The desktop and open Konsole windows change right away. The login screen, boot
splash and boot menu follow by themselves about half a minute later (the splash
is packed into the boot files). Administrators sitting at the computer need no
password for that; everybody else does, and for them picking a wallpaper leaves
login and boot alone. Your own wallpaper and Konsole profile are never replaced.

With a wallpaper of your own, the SuepOS theme makes way: the desktop goes to the
last theme you chose that isn't from SuepOS, or to Breeze if there is none. A
notification offers to keep the SuepOS theme instead. You can also set it:

```sh
suep phosphor --own-wallpaper keep      # the SuepOS theme stays
suep phosphor --own-wallpaper auto      # your last theme, or Breeze (the default)
suep phosphor --own-wallpaper org.kde.breeze.desktop   # always this one
```

Picking a SuepOS wallpaper brings the theme back. Login and boot stay as they are.

SuepOS starts in the mode `suepos.toml` names under `[theme]`.

## What is themed

| Where | What |
|---|---|
| Boot menu | Black, the dotted "andromeda" logo (the release's codename), VT323 and Space Mono |
| Boot splash | Stars streak in, then the disk spins up; its brightness is the progress |
| Login | A live black hole, at most 30 pictures a second, amber clock, status bar |
| Desktop | Dark translucent panel, status widget, the real constellation Andromeda with M31 |
| Loading the desktop | The logo and a light running past. It shows no progress, because nobody knows it |
| Icons | Glowing glyphs on dark tiles for apps, settings and folders. The rest is Breeze |
| Lock screen | The black hole, as a still picture |
| Konsole, fish, fastfetch, spkg | Colors, prompt and the black hole as a logo; all follow the mode |
| Sounds | A low hum at login and quiet clicks and beeps |
| Installer | Same colors and fonts, a step list on the left, slides while it copies |

The black hole only appears at the bookends (boot, login, lock), as planned. It
is also available as a wallpaper.

"Powered by Debian" stays on the login screen, in the installer, in fastfetch and
in the text shown at a terminal login.

## The black hole

`theme/render/blackhole.py` follows light rays backwards through the curved space
around a non-spinning black hole. The disk's temperature falls with distance the
way it does in a real thin disk. The side moving toward you is brighter and
bluer. The colors are what gas of that temperature looks like, so there is no
real green: the green mode has a white disk at 6300 K, the blue one 15000 K.

The rays are followed once, at build time, and saved as a picture that holds, for
each point on the screen, which part of the disk it shows. The login screen's
shader (`theme/files/sddm/disk.frag`) only looks that up and moves the gas, which
costs a graphics chip next to nothing. If the login screen manages fewer than 12
pictures a second it freezes the disk, and without any 3D support it shows a
still. `live=false` in `/etc/suepos/login.conf` always shows the still.

## How it is built

- `theme/palettes.toml` has every color. Nothing else names one.
- `theme/render/` draws the pictures and makes the sounds. None are stored in the
  repo, apart from small previews.
- `theme/make.py` fills the palettes into the files in `theme/files/` and lays
  out the package.
- `theme/build.sh` runs all of that and leaves `suepos-theme_*.deb` in `out/debs/`
  and the installer's and live menu's pictures in `out/theme-art/`. It skips the
  work if nothing changed. `image/build.sh` calls it.
- `theme/render/icons.py` makes the icon theme: Breeze's single-color glyphs, and a
  few drawn there, on tiles. They name colors instead of holding them, so Plasma
  recolors them. To cover another app, add its icon name to the table.
- `suepos-follow-wallpaper.path` (a systemd user unit) runs `phosphor
  --follow-wallpaper` when Plasma saves its settings.
- `phosphor-system` writes the system-wide part: `/etc/suepos/`,
  `/etc/default/grub.d/suepos-theme.cfg`, defaults in `/etc/xdg/`.

A program or script that wants to match can read `/etc/suepos/palette`.

## Tests

`image/test-install.sh` installs SuepOS in a VM, watches the screen from boot
menu to desktop, logs in by typing the password, checks for leftover Debian
branding, changes the mode by command and by wallpaper, and restarts. It fails if the desktop uses more than
1600 MB of memory with nothing open, or more than 5% of the CPU when idle.
`image/test-bootmenu.sh` does the live ISO's menus.

## Publishing

Raise the version in `theme/debian/changelog`, then on the Tachyon:

```fish
theme/build.sh
apt/scripts/publish.sh
```
