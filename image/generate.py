#!/usr/bin/env python3
"""Turn suepos.toml into a live-build config directory.

Usage: generate.py <suepos.toml> <work-dir>

Writes <work-dir>/auto/{config,build,clean} and <work-dir>/config/... so that
`lb config && lb build` in <work-dir> builds the image. Only files this script
owns are written; live-build fills in the rest when `lb config` runs.

What ends up in the image:
  config/package-lists/   every package list in suepos.toml
  config/includes.chroot/ image/rootfs/ as-is, plus generated files (identity,
                          Plasma defaults, Calamares config staged in
                          /usr/share/suepos)
  config/hooks/normal/    scripts run inside the image after packages are in:
                          trim, identity and shell, Flatpak remotes, installer
  config/packages.chroot/ SuepOS's own .debs, copied in by build.sh
"""
import shlex
import shutil
import sys
import tomllib
from pathlib import Path

import calamares

HERE = Path(__file__).resolve().parent
STAGE = "usr/share/suepos"   # generated files the hooks move into place

REQUIRED = {
    "os": ["name", "version", "codename", "edition"],
    "base": ["distribution", "architecture", "mirror", "archive_areas"],
    "image": ["format", "bootloaders"],
    "live": ["username", "hostname", "locale", "keyboard", "timezone"],
    "branding": ["home_url", "support_url", "bug_url", "accent", "background"],
    "desktop": ["environment", "terminal", "packages"],
    "shell": ["default"],
    "installer": ["enabled"],
}
BALOO = ("off", "filenames", "full")


def fail(msg: str) -> None:
    sys.exit(f"suepos.toml: {msg}")


def load(path: Path) -> dict:
    try:
        cfg = tomllib.loads(path.read_text())
    except tomllib.TOMLDecodeError as e:
        fail(f"not valid TOML: {e}")
    for section, keys in REQUIRED.items():
        if section not in cfg:
            fail(f"missing [{section}] section")
        for key in keys:
            if key not in cfg[section]:
                fail(f"missing {section}.{key}")
    if cfg["desktop"]["environment"] != "plasma":
        fail("desktop.environment: only \"plasma\" is supported so far")
    if cfg.get("trim", {}).get("baloo", "off") not in BALOO:
        fail(f"trim.baloo must be one of {', '.join(BALOO)}")
    inst = cfg["installer"]
    if inst["enabled"]:
        for key in ("filesystem", "subvolumes"):
            if key not in inst:
                fail(f"missing installer.{key}")
        if inst["filesystem"] == "btrfs" and not any(sv.get("mount") == "/" for sv in inst["subvolumes"]):
            fail("installer.subvolumes needs one with mount = \"/\"")
    if snapshots(cfg):
        layout = {sv.get("mount"): sv.get("name") for sv in inst.get("subvolumes", [])}
        if inst.get("filesystem") != "btrfs" or layout.get("/") != "@" or layout.get("/.snapshots") != "@snapshots":
            fail("snapshots need installer.filesystem = \"btrfs\", with @ on / and @snapshots on /.snapshots")
    return cfg


def snapshots(cfg: dict) -> bool:
    return cfg["installer"]["enabled"] and cfg.get("snapshots", {}).get("enabled", False)


def image_name(cfg: dict) -> str:
    o = cfg["os"]
    return f"{o['name'].lower()}-{o['version']}-{o['codename']}-{o['edition']}"


def lb_config_args(cfg: dict) -> list[str]:
    b, img, live = cfg["base"], cfg["image"], cfg["live"]
    o = cfg["os"]
    yesno = lambda v: "true" if v else "false"
    boot = [
        "boot=live", "components", "quiet", "splash",
        f"hostname={live['hostname']}",
        f"username={live['username']}",
        f"locales={live['locale']}",
        f"keyboard-layouts={live['keyboard']}",
        f"timezone={live['timezone']}",
    ]
    return [
        "--mode", "debian",
        "--distribution", b["distribution"],
        "--architectures", b["architecture"],
        "--archive-areas", " ".join(b["archive_areas"]),
        "--mirror-bootstrap", b["mirror"],
        "--mirror-chroot", b["mirror"],
        "--mirror-binary", b["mirror"],
        "--security", yesno(b.get("security", True)),
        "--updates", yesno(b.get("updates", True)),
        "--binary-images", img["format"],
        "--bootloaders", ",".join(img["bootloaders"]),
        "--debian-installer", "none",
        "--firmware-chroot", "true",
        "--image-name", image_name(cfg),
        "--iso-application", f"{o['name']} {o['version']}",
        "--iso-publisher", img.get("publisher", o["name"]),
        "--iso-volume", f"{o['name']} {o['version']} {o['codename'].capitalize()}"[:32],
        "--bootappend-live", " ".join(boot),
    ]


def write(path: Path, text: str, mode: int = 0o644) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    path.chmod(mode)


def requested_packages(cfg: dict) -> dict[str, list[str]]:
    """Package lists by name; each becomes one live-build package list."""
    lists = {
        "base": cfg.get("packages", {}).get("install", []),
        "own": cfg.get("packages", {}).get("own", []),
        "desktop": cfg["desktop"]["packages"],
        "shell": cfg["shell"].get("packages", [cfg["shell"]["default"]]),
    }
    if cfg["installer"]["enabled"]:
        lists["installer"] = cfg["installer"].get("packages", [])
    if snapshots(cfg):
        lists["snapshots"] = cfg["snapshots"].get("packages", [])
    return lists


def write_packages(cfg: dict, work: Path) -> None:
    for name, pkgs in requested_packages(cfg).items():
        write(work / f"config/package-lists/suepos-{name}.list.chroot",
              f"# Generated from suepos.toml ({name})\n" + "\n".join(pkgs) + "\n")


def os_release(cfg: dict) -> str:
    o, br, b = cfg["os"], cfg["branding"], cfg["base"]
    codename = o["codename"].capitalize()
    r, g, bl = (int(br["accent"].lstrip("#")[i:i + 2], 16) for i in (0, 2, 4))
    fields = {
        "PRETTY_NAME": f"{o['name']} {o['version']} ({codename})",
        "NAME": o["name"],
        "VERSION_ID": str(o["version"]),
        "VERSION": f"{o['version']} ({codename})",
        # Kept as the Debian codename: third-party repo scripts read it to pick
        # their Debian suite. The SuepOS codename has its own field.
        "VERSION_CODENAME": b["distribution"],
        "SUEPOS_CODENAME": o["codename"],
        "DEBIAN_CODENAME": b["distribution"],
        "ID": o["name"].lower(),
        "ID_LIKE": "debian",
        "VARIANT": o["edition"].capitalize(),
        "VARIANT_ID": o["edition"],
        "HOME_URL": br["home_url"],
        "SUPPORT_URL": br["support_url"],
        "BUG_REPORT_URL": br["bug_url"],
        "ANSI_COLOR": f"38;2;{r};{g};{bl}",
        "LOGO": o["name"].lower(),
    }
    return "".join(f'{k}="{v}"\n' for k, v in fields.items())


def ini(sections: dict[str, dict[str, str]]) -> str:
    out = "# Generated from suepos.toml by image/generate.py\n"
    for name, keys in sections.items():
        out += f"[{name}]\n" + "".join(f"{k}={v}\n" for k, v in keys.items()) + "\n"
    return out


def write_includes(cfg: dict, work: Path) -> None:
    inc = work / "config/includes.chroot"
    shutil.copytree(HERE / "rootfs", inc, dirs_exist_ok=True)
    o = cfg["os"]

    # Identity. The hook diverts Debian's copies and puts these in place.
    write(inc / STAGE / "os-release", os_release(cfg))
    write(inc / STAGE / "issue",
          f"{o['name']} {o['version']} ({o['codename'].capitalize()}) \\n \\l\n\n")
    write(inc / STAGE / "issue.net", f"{o['name']} {o['version']}\n")
    write_art(cfg, inc)

    # The SuepOS APT repo, so installed systems get spkg updates.
    copy(APT / "suepos.sources", inc / "etc/apt/sources.list.d/suepos.sources")
    copy(APT / "keys/suepos-archive-keyring.gpg", inc / "usr/share/keyrings/suepos-archive-keyring.gpg")

    # Plasma defaults for every user (KDE reads /etc/xdg before ~/.config).
    term = cfg["desktop"]["terminal"]
    look = cfg["branding"].get("look", "org.kde.breezedark.desktop")
    general = {"TerminalApplication": term, "TerminalService": f"org.kde.{term}.desktop"}
    if "breezedark" in look:
        general["ColorScheme"] = "BreezeDark"
    write(inc / "etc/xdg/kdeglobals", ini({"General": general, "KDE": {"LookAndFeelPackage": look}}))
    baloo = cfg.get("trim", {}).get("baloo", "off")
    write(inc / "etc/xdg/baloofilerc", ini({
        "Basic Settings": {"Indexing-Enabled": "false" if baloo == "off" else "true"},
        "General": {"only basic indexing": "true" if baloo == "filenames" else "false"},
    }))
    for entry in cfg.get("trim", {}).get("autostart_off", []):
        write(inc / f"etc/skel/.config/autostart/{entry}.desktop",
              ini({"Desktop Entry": {"Type": "Application", "Name": entry, "Hidden": "true"}}))

    if cfg["installer"]["enabled"]:
        for rel, text in calamares.config_files(cfg).items():
            write(inc / STAGE / "calamares" / rel, text)
        slug = o["name"].lower()
        for img in (HERE / "calamares/branding").iterdir():
            dest = inc / STAGE / "calamares/branding" / slug / img.name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(img, dest)
        write(inc / "usr/share/applications/suepos-install.desktop", ini({"Desktop Entry": {
            "Type": "Application",
            "Name": f"Install {o['name']}",
            "Comment": f"Install {o['name']} {o['version']} on this computer",
            "Exec": "/usr/local/bin/suepos-install",
            "Icon": "calamares",
            "Terminal": "false",
            "Categories": "System;",
        }}), 0o755)


ART = HERE / "art"
APT = HERE.parent / "apt"
WALLPAPER = "/usr/share/wallpapers/SuepOS/contents/images/1920x1080.png"
LOGIN = f"/{STAGE}/art/login.png"
GRUB_BG = f"/{STAGE}/art/grub.png"

WALLPAPER_JS = """// Generated from suepos.toml. Plasma runs this once for each new user.
desktops().forEach(function (d) {{
  d.wallpaperPlugin = "org.kde.image";
  d.currentConfigGroup = ["Wallpaper", "org.kde.image", "General"];
  d.writeConfig("Image", "file://{wallpaper}");
}});
"""


def copy(src: Path, dest: Path) -> None:
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy(src, dest)


def write_art(cfg: dict, inc: Path) -> None:
    """SuepOS artwork in place of Debian's (placeholders until Stage 5)."""
    o = cfg["os"]
    copy(ART / "wallpaper.png", inc / WALLPAPER.lstrip("/"))
    write(inc / "usr/share/wallpapers/SuepOS/metadata.json",
          '{"KPlugin": {"Id": "SuepOS", "Name": "%s", "License": "CC-BY-SA-4.0"}}\n' % o["name"])
    copy(ART / "login.png", inc / LOGIN.lstrip("/"))
    copy(ART / "grub.png", inc / GRUB_BG.lstrip("/"))
    copy(HERE / "calamares/branding/logo.png", inc / f"usr/share/pixmaps/{o['name'].lower()}.png")

    # Desktop wallpaper (zz- so it runs after any distro script) and lock screen.
    write(inc / "usr/share/plasma/shells/org.kde.plasma.desktop/contents/updates/zz-suepos-wallpaper.js",
          WALLPAPER_JS.format(wallpaper=WALLPAPER))
    write(inc / "etc/xdg/kscreenlockerrc", ini({
        "Greeter][Wallpaper][org.kde.image][General": {"Image": f"file://{LOGIN}"}}))

    # Login screen: plain Breeze with the SuepOS background.
    write(inc / "etc/sddm.conf.d/10-suepos.conf", ini({"Theme": {"Current": "breeze"}}))
    write(inc / "usr/share/sddm/themes/breeze/theme.conf.user", ini({"General": {
        "type": "image", "background": LOGIN}}))

    # Installed GRUB menu.
    write(inc / "etc/default/grub.d/suepos.cfg",
          "# Generated from suepos.toml\n"
          f'GRUB_DISTRIBUTOR="{o["name"]}"\nGRUB_BACKGROUND="{GRUB_BG}"\n')


SPLASH_SVG = """<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="640" height="480">
<image width="640" height="480" href="data:image/png;base64,{b64}" xlink:href="data:image/png;base64,{b64}"/>
</svg>
"""


def write_bootloaders(cfg: dict, work: Path) -> None:
    """The live ISO's boot menu: live-build's own templates, with SuepOS art."""
    src = Path("/usr/share/live/build/bootloaders")
    if not src.is_dir():
        print(f"! {src} not found; the live boot menu keeps live-build's look", file=sys.stderr)
        return
    dst = work / "config/bootloaders"
    shutil.copytree(src, dst, symlinks=True, dirs_exist_ok=True)
    name = cfg["os"]["name"]
    png = (ART / "splash.png").read_bytes()
    b64 = __import__("base64").b64encode(png).decode()
    for f in dst.rglob("*"):
        if f.is_symlink() or not f.is_file():
            continue
        if f.name.startswith("splash."):
            if f.suffix == ".png":
                f.write_bytes(png)
            elif ".svg" in f.name:
                f.write_text(SPLASH_SVG.format(b64=b64))
        elif f.suffix in (".cfg", ".in", ".txt"):
            text = f.read_text(errors="surrogateescape")
            new = text.replace("Debian GNU/Linux", name)
            if new != text:
                f.write_text(new, errors="surrogateescape")


def hook(name: str, body: str) -> str:
    return f"#!/bin/sh\n# {name}: generated from suepos.toml by image/generate.py\nset -e\n{body}"


TRIM = r"""
protected="{protected}"
remove=""
for p in {remove}; do
  dpkg-query -W -f='${{Status}}' "$p" 2>/dev/null | grep -q 'install ok installed' || continue
  # Skip one that would take a package suepos.toml asked for along with it.
  hit=""
  for q in $(apt-get -s purge "$p" | sed -n 's/^Purg \([^ ]*\).*/\1/p'); do
    case " $protected " in *" $q "*) hit="$q" ;; esac
  done
  if [ -n "$hit" ]; then
    echo "! Trim: keeping $p, because removing it would also remove $hit"
  else
    remove="$remove $p"
  fi
done
if [ -z "$remove" ]; then echo "■ Trim: nothing to remove"; exit 0; fi
echo "■ Trim: purging$remove"
apt-get purge -y $remove
apt-get autoremove --purge -y
"""

IDENTITY = r"""
# Divert Debian's files so base-files upgrades can't put them back.
for f in /usr/lib/os-release /etc/issue /etc/issue.net; do
  dpkg-divert --quiet --local --rename --divert "$f.debian" --add "$f"
done
install -m 644 /{stage}/os-release /usr/lib/os-release
ln -sf ../usr/lib/os-release /etc/os-release
install -m 644 /{stage}/issue /etc/issue
install -m 644 /{stage}/issue.net /etc/issue.net
rm -f /{stage}/os-release /{stage}/issue /{stage}/issue.net

# Default login shell for new users (adduser for the live user, useradd for
# the installer). Root keeps bash.
sed -i 's|^#\?DSHELL=.*|DSHELL={shell}|' /etc/adduser.conf
if grep -q '^#\?SHELL=' /etc/default/useradd; then
  sed -i 's|^#\?SHELL=.*|SHELL={shell}|' /etc/default/useradd
else
  echo 'SHELL={shell}' >> /etc/default/useradd
fi

# Boot splash, then rebuild the live initramfs so the live boot shows it too.
if command -v plymouth-set-default-theme >/dev/null; then
  plymouth-set-default-theme {plymouth}
  update-initramfs -u -k all
fi
"""

INSTALLER = r"""
rm -rf /etc/calamares
mv /{stage}/calamares /etc/calamares
systemctl enable suepos-live-session.service
"""


FLATPAK = r"""
# Needs the internet: the remote's signing key comes with the .flatpakrepo.
for try in 1 2 3; do
  flatpak remote-add --system --if-not-exists {name} {url} && exit 0
  sleep 5
done
echo "! Couldn't set up the Flatpak remote {name}" >&2
exit 1
"""


def write_hooks(cfg: dict, work: Path) -> None:
    d = work / "config/hooks/normal"
    trim = cfg.get("trim", {})
    protected = sorted({p for pkgs in requested_packages(cfg).values() for p in pkgs})
    if trim.get("remove"):
        write(d / "0500-suepos-trim.hook.chroot", hook("trim", TRIM.format(
            protected=" ".join(protected),
            remove=" ".join(shlex.quote(p) for p in trim["remove"]))), 0o755)
    write(d / "0510-suepos-identity.hook.chroot", hook("identity", IDENTITY.format(
        stage=STAGE, shell=f"/usr/bin/{cfg['shell']['default']}",
        plymouth=shlex.quote(cfg["branding"].get("plymouth", "bgrt")))), 0o755)
    for i, r in enumerate(cfg.get("flatpak", {}).get("remotes", [])):
        write(d / f"0515-suepos-flatpak-{i}.hook.chroot", hook("flatpak", FLATPAK.format(
            name=shlex.quote(r["name"]), url=shlex.quote(r["url"]))), 0o755)
    if cfg["installer"]["enabled"]:
        write(d / "0520-suepos-installer.hook.chroot",
              hook("installer", INSTALLER.format(stage=STAGE)), 0o755)


def main() -> None:
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    cfg = load(Path(sys.argv[1]))
    work = Path(sys.argv[2])

    flat = lb_config_args(cfg)
    args = " \\\n  ".join(f"{flat[i]} {shlex.quote(flat[i + 1])}" for i in range(0, len(flat), 2))
    write(work / "auto/config",
          "#!/bin/sh\n# Generated from suepos.toml by image/generate.py. Do not edit.\n"
          f"set -e\nlb config noauto \\\n  {args} \\\n  \"$@\"\n", 0o755)
    write(work / "auto/build",
          "#!/bin/sh\nset -e\nlb build noauto \"$@\" 2>&1 | tee build.log\n", 0o755)
    write(work / "auto/clean",
          "#!/bin/sh\nset -e\nlb clean noauto \"$@\"\nrm -f config/binary config/bootstrap "
          "config/chroot config/common config/source build.log\n", 0o755)

    write_packages(cfg, work)
    write_includes(cfg, work)
    write_hooks(cfg, work)
    write_bootloaders(cfg, work)

    print(image_name(cfg))


if __name__ == "__main__":
    main()
